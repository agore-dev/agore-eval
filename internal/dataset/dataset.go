// Package dataset 提供数据驱动 Benchmark 的行数据源：
// HuggingFace 数据集（datasets-server /rows API）与本地 JSONL 文件。
// 所有字段在返回前字符串化，供 Benchmark 模板（.Row / .RowIndex）渲染。
package dataset

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Source 描述一行数据的来源，字段与 Benchmark YAML 的 data: 一一对应。
type Source struct {
	Source string // huggingface | file
	Repo   string // huggingface: 数据集 repo id
	Config string // huggingface: 可选 config 名
	Split  string // huggingface: 可选 split 名
	Limit  int    // huggingface: 最大行数，<=0 表示不限
	Path   string // file: JSONL 文件路径（绝对路径，由 config 解析）

	Revision       string // huggingface: lock 中的 revision，仅用于缓存 key/溯源
	ExpectedRows   int    // lock 中的行数，>0 时校验
	ExpectedSHA256 string // lock 中的行数据 hash，非空时校验
	Offline        bool   // 只读缓存，缺缓存时报错
	Refresh        bool   // 忽略缓存，重新拉取
}

// Row 是一行数据：全部字段字符串化。
type Row = map[string]string

var (
	hubBaseURL      = "https://huggingface.co"
	datasetsBaseURL = "https://datasets-server.huggingface.co"
	httpClient      = &http.Client{Timeout: 120 * time.Second}
)

func init() {
	// 与 huggingface_hub 的 HF_ENDPOINT 惯例一致：指向自托管镜像或测试端点。
	if base := os.Getenv("HF_ENDPOINT"); base != "" {
		hubBaseURL = strings.TrimRight(base, "/")
		datasetsBaseURL = strings.TrimRight(base, "/")
	}
}

// Fetch 拉取行数据。HuggingFace 结果缓存在用户缓存目录，二次调用离线可用；
// 本地文件每次直接读取，避免数据修改后命中过期缓存。
func Fetch(ctx context.Context, src Source) ([]Row, error) {
	useCache := src.Source != "file"
	if useCache && !src.Refresh {
		if cached, ok := readCache(src); ok {
			if err := verify(cached, src); err == nil {
				return cached, nil
			} else if src.Offline {
				return nil, err
			}
		}
	}
	if src.Offline && src.Source != "file" {
		return nil, fmt.Errorf("no cached data for %s (offline mode)", src.Repo)
	}
	var (
		rows []Row
		err  error
	)
	switch src.Source {
	case "huggingface":
		rows, err = fetchHuggingFace(ctx, src)
	case "file":
		rows, err = fetchFile(src.Path)
	default:
		return nil, fmt.Errorf("unknown data source %q (use huggingface or file)", src.Source)
	}
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("data source returned no rows")
	}
	if err := verify(rows, src); err != nil {
		return nil, err
	}
	if useCache {
		writeCache(src, rows)
	}
	return rows, nil
}

// HashRows returns the stable SHA-256 of a fetched row set. Rows are hashed in
// order as compact JSON, which is also what the row cache stores.
func HashRows(rows []Row) (string, error) {
	h := sha256.New()
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			return "", err
		}
		h.Write(b)
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verify(rows []Row, src Source) error {
	if src.ExpectedRows > 0 && len(rows) != src.ExpectedRows {
		return fmt.Errorf("data row count %d does not match benchmark.lock.json (%d)", len(rows), src.ExpectedRows)
	}
	if src.ExpectedSHA256 != "" {
		got, err := HashRows(rows)
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, src.ExpectedSHA256) {
			return fmt.Errorf("data hash %s does not match benchmark.lock.json (%s); run benchmark sync --check", got, src.ExpectedSHA256)
		}
	}
	return nil
}

// ResolveSplit returns the concrete config/split that Fetch would use.
func ResolveSplit(ctx context.Context, src Source) (string, string, error) {
	return resolveSplit(ctx, src)
}

// LatestRevision returns the current HuggingFace dataset commit SHA.
func LatestRevision(ctx context.Context, repo string) (string, error) {
	var out struct {
		SHA string `json:"sha"`
	}
	if err := getJSON(ctx, hubBaseURL+"/api/datasets/"+escapeRepo(repo), &out); err != nil {
		return "", err
	}
	if out.SHA == "" {
		return "", fmt.Errorf("dataset %s returned no revision", repo)
	}
	return out.SHA, nil
}

// fetchHuggingFace 经 datasets-server 的 /rows API 分页拉取行。
// 每页最多 100 行；limit <= 0 表示拉取整个 split。
func fetchHuggingFace(ctx context.Context, src Source) ([]Row, error) {
	config, split, err := resolveSplit(ctx, src)
	if err != nil {
		return nil, err
	}
	offset := 0
	var rows []Row
	for src.Limit <= 0 || len(rows) < src.Limit {
		length := 100
		if src.Limit > 0 && length > src.Limit-len(rows) {
			length = src.Limit - len(rows)
		}
		q := fmt.Sprintf("dataset=%s&config=%s&split=%s&offset=%d&length=%d",
			url.QueryEscape(src.Repo), url.QueryEscape(config), url.QueryEscape(split), offset, length)
		var page struct {
			Rows []struct {
				Row map[string]any `json:"row"`
			} `json:"rows"`
			NumRowsTotal int `json:"num_rows_total"`
		}
		if err := getJSON(ctx, datasetsBaseURL+"/rows?"+q, &page); err != nil {
			return nil, err
		}
		if len(page.Rows) == 0 {
			break
		}
		for _, r := range page.Rows {
			rows = append(rows, stringifyRow(r.Row))
			if src.Limit > 0 && len(rows) >= src.Limit {
				break
			}
		}
		if offset+len(page.Rows) >= page.NumRowsTotal {
			break
		}
		offset += len(page.Rows)
	}
	return rows, nil
}

// resolveSplit 补全缺省的 config/split（datasets-server /splits 返回有序列表）。
func resolveSplit(ctx context.Context, src Source) (string, string, error) {
	if src.Config != "" && src.Split != "" {
		return src.Config, src.Split, nil
	}
	var out struct {
		Splits []struct {
			Config string `json:"config"`
			Split  string `json:"split"`
		} `json:"splits"`
	}
	if err := getJSON(ctx, datasetsBaseURL+"/splits?dataset="+url.QueryEscape(src.Repo), &out); err != nil {
		return "", "", err
	}
	if len(out.Splits) == 0 {
		return "", "", fmt.Errorf("dataset %s has no splits", src.Repo)
	}
	for _, s := range out.Splits {
		if (src.Config == "" || src.Config == s.Config) &&
			(src.Split == "" || src.Split == s.Split) {
			return s.Config, s.Split, nil
		}
	}
	return "", "", fmt.Errorf("config %q / split %q not found in %s", src.Config, src.Split, src.Repo)
}

// fetchFile 读取本地 JSONL：每行一个 JSON 对象。
func fetchFile(path string) ([]Row, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []Row
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			return nil, fmt.Errorf("rows line %d: %w", i+1, err)
		}
		rows = append(rows, stringifyRow(m))
	}
	return rows, nil
}

func getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	if token := os.Getenv("HF_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if code := resp.Header.Get("X-Error-Code"); code != "" {
			return fmt.Errorf("%s returned %d (%s)", endpoint, resp.StatusCode, code)
		}
		return fmt.Errorf("%s returned %d", endpoint, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// stringifyRow 把 JSON 行的全部字段字符串化（嵌套结构 fmt.Sprint 兜底）。
func stringifyRow(m map[string]any) Row {
	out := Row{}
	for k, v := range m {
		switch t := v.(type) {
		case string:
			out[k] = t
		case bool:
			out[k] = strconv.FormatBool(t)
		case float64:
			out[k] = strconv.FormatFloat(t, 'g', -1, 64)
		case nil:
			out[k] = ""
		default:
			out[k] = fmt.Sprint(t)
		}
	}
	return out
}

// cacheFile 返回数据源对应的缓存文件路径（key 为来源参数摘要）。
func cacheFile(src Source) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%d|%s|%s", src.Source, src.Repo, src.Config, src.Split, src.Limit, src.Path, src.Revision)))
	name := hex.EncodeToString(h[:])[:16] + ".jsonl"
	return filepath.Join(dir, "agore-eval", "datasets", name), nil
}

func readCache(src Source) ([]Row, bool) {
	path, err := cacheFile(src)
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var rows []Row
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row Row
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, false
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, false
	}
	return rows, true
}

func writeCache(src Source, rows []Row) {
	path, err := cacheFile(src)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	var sb strings.Builder
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			return
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	_ = os.WriteFile(path, []byte(sb.String()), 0o644)
}

func escapeRepo(repo string) string {
	parts := strings.Split(repo, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
