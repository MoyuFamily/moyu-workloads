// Package moyu migrates the managed chatgpt2api v1 state to v2 once.
package moyu

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/basketikun/chatgpt2api/internal/repository"
	"gorm.io/gorm/logger"
)

type record map[string]any

func text(item record, key string) string {
	value, _ := item[key].(string)
	return value
}

func number(item record, key string) int {
	value, _ := item[key].(float64)
	return int(value)
}

func flag(item record, key string) bool {
	value, _ := item[key].(bool)
	return value
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func parseTime(value string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("invalid legacy file %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".moyu-write-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(output, input)
	if err == nil {
		err = output.Sync()
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	return err
}

// Snapshot the stopped v1 application before the v2 scheduler can alter files.
func backup(root string) error {
	destination, err := os.MkdirTemp(root, ".moyu-v1-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(destination)
	config := filepath.Join(root, "config.json")
	if _, err := os.Stat(config); err == nil {
		if err := copyFile(config, filepath.Join(destination, "config.json")); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dataRoot := filepath.Join(root, "data")
	err = filepath.WalkDir(dataRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(dataRoot, path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".moyu-migration-") {
			return nil
		}
		target := filepath.Join(destination, "data", relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("legacy data contains a non-regular file")
		}
		return copyFile(path, target)
	})
	if err != nil {
		return err
	}
	name := "legacy-v1-backup-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	return os.Rename(destination, filepath.Join(root, name))
}

func selected(source record, names ...string) record {
	result := record{}
	for _, name := range names {
		if value, ok := source[name]; ok {
			result[name] = value
		}
	}
	return result
}

func configure(root string) error {
	path := filepath.Join(root, "config.yaml")
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	oldPath := filepath.Join(root, "config.json")
	if _, err := os.Stat(oldPath); errors.Is(err, os.ErrNotExist) {
		data, err := os.ReadFile("/app/config.yaml")
		if err != nil {
			return err
		}
		return writeAtomic(path, data)
	} else if err != nil {
		return err
	}
	var old record
	if err := readJSON(oldPath, &old); err != nil {
		return err
	}
	next := selected(old, "proxy", "global_system_prompt", "default_upstream_model_name", "default_thinking_effort", "image_model_name", "max_upload_mb", "chat_completion_cache", "third_party_apps")
	baseURL := os.Getenv("CHATGPT2API_BASE_URL")
	if baseURL == "" {
		baseURL = text(old, "base_url")
	}
	next["base_url"] = strings.TrimRight(baseURL, "/")
	account := record{}
	for oldName, newName := range map[string]string{
		"refresh_account_interval_minute":        "refresh_interval_minute",
		"auto_remove_invalid_accounts":           "auto_remove_invalid",
		"image_remove_conversation_after_result": "remove_conversation_after_result",
	} {
		if value, ok := old[oldName]; ok {
			account[newName] = value
		}
	}
	next["account"] = account
	image := record{}
	for oldName, newName := range map[string]string{
		"image_retention_days":         "retention_days",
		"image_poll_timeout_secs":      "poll_timeout_secs",
		"image_poll_interval_secs":     "poll_interval_secs",
		"image_poll_initial_wait_secs": "poll_initial_wait_secs",
		"image_account_concurrency":    "account_concurrency",
	} {
		if value, ok := old[oldName]; ok {
			image[newName] = value
		}
	}
	if storage, ok := old["image_storage"].(map[string]any); ok {
		image["storage"] = selected(storage, "enabled", "mode", "webdav_url", "webdav_username", "webdav_password", "webdav_root_path", "public_base_url")
	}
	next["image"] = image
	if runtime, ok := old["proxy_runtime"].(map[string]any); ok {
		proxy := selected(runtime, "enabled", "egress_mode", "proxy_url", "resource_proxy_url")
		if clearance, ok := runtime["clearance"].(map[string]any); ok {
			proxy["clearance"] = selected(clearance, "mode", "cf_cookies", "cf_clearance", "user_agent", "flaresolverr_url", "timeout_sec", "refresh_interval")
		}
		next["proxy_runtime"] = proxy
	}
	// JSON is valid YAML and avoids introducing an extra conversion dependency.
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

func importAccounts(ctx context.Context, repo *repository.Repository, dataRoot string) (int, error) {
	var old []record
	if err := readJSON(filepath.Join(dataRoot, "accounts.json"), &old); err != nil {
		return 0, err
	}
	items := make([]repository.Account, 0, len(old))
	for _, entry := range old {
		email := text(entry, "email")
		access := text(entry, "access_token")
		if email == "" || access == "" {
			return 0, errors.New("legacy account is missing email or access token")
		}
		isCodex := text(entry, "source_type") == "codex"
		parts := strings.Split(access, ".")
		if len(parts) == 3 {
			if payload, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
				var claims record
				if json.Unmarshal(payload, &claims) == nil && text(claims, "client_id") == "app_EMoamEEZ73f0CkXaXp7hrann" {
					isCodex = true
				}
			}
		}
		status := text(entry, "status")
		if status == "" {
			status = "正常"
		}
		if flag(entry, "disabled") {
			status = "禁用"
		}
		kind := text(entry, "type")
		if kind == "" {
			kind = "free"
		}
		created := text(entry, "created_at")
		if created == "" {
			created = time.Now().UTC().Format(time.RFC3339)
		}
		quota := number(entry, "quota")
		items = append(items, repository.Account{
			AccessToken: access, RefreshToken: text(entry, "refresh_token"), IDToken: text(entry, "id_token"),
			Email: &email, UserID: optionalString(text(entry, "user_id")), AccountID: text(entry, "account_id"),
			Type: kind, IsCodex: isCodex, Status: status, Quota: quota, Remaining: quota,
			Proxy: text(entry, "proxy"), Success: number(entry, "success"), Fail: number(entry, "fail"),
			ResetAfter: optionalString(text(entry, "restore_at")), LastUsedAt: optionalString(text(entry, "last_used_at")),
			LastRefreshAt: optionalString(text(entry, "last_refresh")), LastError: optionalString(text(entry, "last_refresh_error")), CreatedAt: created,
		})
	}
	if len(items) == 0 {
		return 0, nil
	}
	added, updated, err := repo.SaveAccounts(ctx, items)
	if err == nil && (added != len(items) || updated != 0) {
		return 0, errors.New("legacy accounts contain duplicate emails")
	}
	return added, err
}

func importKeys(ctx context.Context, repo *repository.Repository, dataRoot string) (int, error) {
	var old struct {
		Items []record `json:"items"`
	}
	if err := readJSON(filepath.Join(dataRoot, "auth_keys.json"), &old); err != nil {
		return 0, err
	}
	for _, entry := range old.Items {
		hash := text(entry, "key_hash")
		if decoded, err := hex.DecodeString(hash); err != nil || len(decoded) != 32 {
			return 0, errors.New("legacy key hash is invalid")
		}
		created := parseTime(text(entry, "created_at"))
		if created.IsZero() {
			return 0, errors.New("legacy key creation time is invalid")
		}
		used := parseTime(text(entry, "last_used_at"))
		var lastUsed *time.Time
		if !used.IsZero() {
			lastUsed = &used
		}
		enabled, exists := entry["enabled"].(bool)
		if !exists {
			enabled = true
		}
		item := repository.APIKey{ID: text(entry, "id"), Name: text(entry, "name"), Role: text(entry, "role"),
			Key: repository.LegacyKeyPrefix + strings.ToLower(hash), Plan: "free,plus,team,pro", Route: "web,codex",
			Enabled: enabled, CreatedAt: created, LastUsedAt: lastUsed}
		if item.ID == "" || item.Name == "" || (item.Role != "user" && item.Role != "admin") {
			return 0, errors.New("legacy key metadata is invalid")
		}
		if err := repo.SaveAPIKey(ctx, item); err != nil {
			return 0, err
		}
	}
	return len(old.Items), nil
}

func importCPA(ctx context.Context, repo *repository.Repository, dataRoot string) (int, error) {
	var old []struct {
		ID        string               `json:"id"`
		Name      string               `json:"name"`
		BaseURL   string               `json:"base_url"`
		SecretKey string               `json:"secret_key"`
		ImportJob repository.ImportJob `json:"import_job"`
	}
	if err := readJSON(filepath.Join(dataRoot, "cpa_config.json"), &old); err != nil {
		return 0, err
	}
	for _, entry := range old {
		item := repository.CPA{ID: entry.ID, Name: entry.Name, BaseURL: entry.BaseURL, SecretKey: entry.SecretKey, ImportJob: entry.ImportJob}
		if item.ID == "" {
			return 0, errors.New("legacy CPA id is missing")
		}
		if err := repo.SaveCPA(ctx, item); err != nil {
			return 0, err
		}
	}
	return len(old), nil
}

func importImages(ctx context.Context, repo *repository.Repository, dataRoot string) (int, error) {
	var old struct {
		Items map[string]record `json:"items"`
	}
	if err := readJSON(filepath.Join(dataRoot, "image_index.json"), &old); err != nil {
		return 0, err
	}
	paths := make([]string, 0, len(old.Items))
	for path := range old.Items {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		entry := old.Items[path]
		clean := filepath.ToSlash(filepath.Clean(path))
		if clean != path || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "../") {
			return 0, errors.New("legacy image path is invalid")
		}
		width, height := number(entry, "width"), number(entry, "height")
		var widthPtr, heightPtr *int
		if width > 0 {
			widthPtr = &width
		}
		if height > 0 {
			heightPtr = &height
		}
		contentType := mime.TypeByExtension(filepath.Ext(path))
		item := repository.File{Path: path, Kind: "image", Name: filepath.Base(path), Date: text(entry, "date"),
			Size: int64(number(entry, "size")), ContentType: contentType, Storage: text(entry, "storage"),
			Local: flag(entry, "local"), WebDAV: flag(entry, "webdav"), RemoteURL: text(entry, "remote_url"),
			Width: widthPtr, Height: heightPtr, CreatedAt: text(entry, "created_at")}
		if err := repo.SaveFile(ctx, item); err != nil {
			return 0, err
		}
	}
	return len(paths), nil
}

func importTasks(ctx context.Context, repo *repository.Repository, dataRoot string) (int, error) {
	var old struct {
		Tasks []record `json:"tasks"`
	}
	if err := readJSON(filepath.Join(dataRoot, "image_tasks.json"), &old); err != nil {
		return 0, err
	}
	mapping := map[string]int64{}
	for _, entry := range old.Tasks {
		created, updated := parseTime(text(entry, "created_at")), parseTime(text(entry, "updated_at"))
		if created.IsZero() || updated.IsZero() || text(entry, "owner_id") == "" || text(entry, "id") == "" {
			return 0, errors.New("legacy task metadata is invalid")
		}
		kind := "image_generation"
		if text(entry, "mode") == "edit" {
			kind = "image_edit"
		}
		results, _ := entry["data"].([]any)
		count := len(results)
		if count == 0 {
			count = 1
		}
		item := repository.Task{OwnerID: text(entry, "owner_id"), Title: "历史图片任务", Type: kind,
			Status: text(entry, "status"), Model: text(entry, "model"), Size: text(entry, "size"),
			Quality: text(entry, "quality"), OutputCount: count, Error: text(entry, "error"),
			Progress: text(entry, "progress"), CreatedAt: created, UpdatedAt: updated}
		if duration, ok := entry["duration_ms"].(float64); ok {
			value := int(duration)
			item.DurationMS = &value
		}
		var err error
		item, err = repo.SaveTask(ctx, item)
		if err != nil {
			return 0, err
		}
		mapped := make([]repository.TaskResult, 0, len(results))
		content := make([]map[string]any, 0, len(results))
		for position, value := range results {
			result, ok := value.(map[string]any)
			if !ok {
				return 0, errors.New("legacy task result is invalid")
			}
			mapped = append(mapped, repository.TaskResult{Position: position, Type: "image", Name: fmt.Sprintf("image-%d.png", position+1),
				URL: text(result, "url"), RevisedPrompt: text(result, "revised_prompt"), ContentType: "image/png"})
			if imageURL := text(result, "url"); imageURL != "" {
				content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": imageURL}})
			}
		}
		if err := repo.ReplaceTaskResults(ctx, item.ID, mapped); err != nil {
			return 0, err
		}
		var message any = content
		if len(content) == 0 {
			message = text(entry, "error")
		}
		conversation, err := repo.SaveConversation(ctx, repository.Conversation{
			OwnerID: item.OwnerID, Title: "历史图片任务 " + created.Format("2006-01-02"), Type: "image", Model: item.Model,
			Messages: []map[string]any{{"role": "assistant", "content": message}},
			Extra:    map[string]any{"legacy_task_id": text(entry, "id")}, CreatedAt: created, UpdatedAt: updated,
		})
		if err != nil {
			return 0, err
		}
		item.HistoryID, item.TurnID = &conversation.ID, &item.ID
		if _, err := repo.SaveTask(ctx, item); err != nil {
			return 0, err
		}
		mapping[text(entry, "owner_id")+":"+text(entry, "id")] = item.ID
	}
	encoded, err := json.Marshal(mapping)
	if err != nil {
		return 0, err
	}
	if err := writeAtomic(filepath.Join(dataRoot, ".moyu-v1-task-ids.json"), encoded); err != nil {
		return 0, err
	}
	return len(old.Tasks), nil
}

func importLogs(ctx context.Context, repo *repository.Repository, dataRoot string) (int, error) {
	file, err := os.Open(filepath.Join(dataRoot, "logs.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	batch := make([]repository.Log, 0, 250)
	seen := map[string]bool{}
	line, count := 0, 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := repo.ImportLegacyLogs(ctx, batch); err != nil {
			return err
		}
		batch = batch[:0]
		return nil
	}
	for scanner.Scan() {
		line++
		var entry record
		if json.Unmarshal(scanner.Bytes(), &entry) != nil {
			continue
		}
		id := text(entry, "id")
		if id == "" || seen[id] {
			sum := sha1.Sum([]byte(fmt.Sprintf("%d:%s", line-1, scanner.Text())))
			id = hex.EncodeToString(sum[:])[:24]
		}
		seen[id] = true
		when := parseTime(text(entry, "time"))
		if when.IsZero() {
			when = time.Unix(0, 0).UTC()
		}
		detail, _ := entry["detail"].(map[string]any)
		if detail == nil {
			detail = map[string]any{}
		}
		detail["legacy_type"] = text(entry, "type")
		batch = append(batch, repository.Log{ID: id, Time: when, Summary: text(entry, "summary"), Detail: detail})
		count++
		if len(batch) == cap(batch) {
			if err := flush(); err != nil {
				return 0, err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return count, flush()
}

// Migrate is called only by the managed bootstrap before starting the server.
func Migrate() error {
	root := os.Getenv("MOYU_WORKLOAD_ROOT")
	if root == "" {
		return errors.New("MOYU_WORKLOAD_ROOT is required")
	}
	dataRoot := filepath.Join(root, "data")
	if err := os.MkdirAll(dataRoot, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, ".moyu-migration.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	database := filepath.Join(dataRoot, "chatgpt2api.db")
	if _, err := os.Stat(database); err == nil {
		return configure(root)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := backup(root); err != nil {
		return fmt.Errorf("v1 backup: %w", err)
	}
	if err := configure(root); err != nil {
		return fmt.Errorf("v1 configuration: %w", err)
	}
	temporary, err := os.CreateTemp(dataRoot, ".moyu-migration-*.db")
	if err != nil {
		return err
	}
	tempPath := temporary.Name()
	if err := temporary.Close(); err != nil {
		return err
	}
	defer os.Remove(tempPath)
	defer os.Remove(tempPath + "-wal")
	defer os.Remove(tempPath + "-shm")
	logger.Default = logger.Default.LogMode(logger.Silent)
	repo, err := repository.Open("sqlite:///" + tempPath)
	if err != nil {
		return fmt.Errorf("create migration database: %w", err)
	}
	ctx := context.Background()
	counts := map[string]int{}
	for _, step := range []struct {
		name string
		run  func(context.Context, *repository.Repository, string) (int, error)
	}{
		{"accounts", importAccounts}, {"keys", importKeys}, {"cpa", importCPA},
		{"images", importImages}, {"tasks", importTasks}, {"logs", importLogs},
	} {
		counts[step.name], err = step.run(ctx, repo, dataRoot)
		if err != nil {
			repo.Close()
			return fmt.Errorf("migrate %s: %w", step.name, err)
		}
	}
	if err := repo.Close(); err != nil {
		return err
	}
	if info, err := os.Stat(tempPath + "-wal"); err == nil && info.Size() != 0 {
		return errors.New("migration database still has an uncheckpointed WAL")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(tempPath, database); err != nil {
		return err
	}
	result, _ := json.Marshal(counts)
	fmt.Printf("[moyu] v1 migration complete %s\n", result)
	return nil
}
