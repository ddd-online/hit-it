package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
)

const (
	newsURLTpl = "https://search-api-web.eastmoney.com/search/jsonp?cb=cb&param=%s"
	annURLTpl  = "https://np-anotice-stock.eastmoney.com/api/security/ann?sr=-1&page_size=%d&page_index=1&ann_type=A&stock_list=%s&f_node=0&s_node=0"
	annPageTpl = "https://data.eastmoney.com/notices/detail/%s/%s.html"
)

type NewsItem struct {
	Time   string `json:"time"`
	Title  string `json:"title"`
	Source string `json:"source"`
	URL    string `json:"url"`
}

type Announcement struct {
	Date  string `json:"date"`
	Type  string `json:"type"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type NewsPayload struct {
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	News          []NewsItem     `json:"news"`
	Announcements []Announcement `json:"announcements"`
	Note          string         `json:"note"`
}

func ValidateSecCode(code string) bool {
	if len(code) != 8 {
		return false
	}
	prefix := code[:2]
	if prefix != "sh" && prefix != "sz" && prefix != "bj" {
		return false
	}
	for _, r := range code[2:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func fetchNewsItems(ctx context.Context, code string, num int) (string, []NewsItem, error) {
	quote, err := FetchQuote(ctx, code)
	if err != nil {
		return "", nil, err
	}
	if quote == nil {
		return "", nil, fmt.Errorf("未取到 %s 的行情，代码可能有误或已退市", code)
	}
	keyword := quote.Name
	if keyword == "" {
		keyword = code[2:]
	}
	payload := map[string]any{
		"uid":           "",
		"keyword":       keyword,
		"type":          []string{"cmsArticleWebOld"},
		"client":        "web",
		"clientType":    "web",
		"clientVersion": "curr",
		"param": map[string]any{
			"cmsArticleWebOld": map[string]any{
				"searchScope": "default",
				"sort":        "default",
				"pageIndex":   1,
				"pageSize":    num,
				"preTag":      "",
				"postTag":     "",
			},
		},
	}
	encoded, _ := json.Marshal(payload)
	text, err := httpc.Default.GetString(
		ctx, fmt.Sprintf(newsURLTpl, url.QueryEscape(string(encoded))),
		sinaRef, 20*time.Second,
	)
	if err != nil {
		return keyword, nil, err
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "cb(") && strings.HasSuffix(text, ")") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "cb("), ")")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return keyword, nil, err
	}
	itemsRaw := anyMapSlice(anyMap(doc["result"])["cmsArticleWebOld"])
	items := make([]NewsItem, 0, len(itemsRaw))
	for _, it := range itemsRaw {
		title := ToString(it["title"])
		if title == "" {
			continue
		}
		date := ToString(it["date"])
		if len(date) > 16 {
			date = date[:16]
		}
		source := ToString(it["mediaName"])
		if source == "" {
			source = "东方财富"
		}
		items = append(items, NewsItem{
			Time:   date,
			Title:  title,
			Source: source,
			URL:    ToString(it["url"]),
		})
	}
	return keyword, items, nil
}

func fetchAnnouncements(ctx context.Context, code string, num int) ([]Announcement, error) {
	digits := code[2:]
	var doc map[string]any
	link := fmt.Sprintf(annURLTpl, num, digits)
	if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 20*time.Second, &doc); err != nil {
		return nil, err
	}
	rows := anyMapSlice(anyMap(doc["data"])["list"])
	items := make([]Announcement, 0, len(rows))
	for _, it := range rows {
		title := ToString(it["title"])
		if title == "" {
			continue
		}
		date := ToString(it["display_time"])
		if date == "" {
			date = ToString(it["notice_date"])
		}
		if len(date) > 16 {
			date = date[:16]
		}
		types := make([]string, 0)
		if columns, ok := it["columns"].([]any); ok {
			for _, rawColumn := range columns {
				column := anyMap(rawColumn)
				if name := ToString(column["column_name"]); name != "" {
					types = append(types, name)
				}
			}
		}
		typeText := "-"
		if len(types) > 0 {
			typeText = strings.Join(types, "/")
		}
		items = append(items, Announcement{
			Date:  date,
			Type:  typeText,
			Title: title,
			URL: fmt.Sprintf(
				annPageTpl, digits, ToString(it["art_code"])),
		})
	}
	return items, nil
}

func FetchNews(ctx context.Context, code string, newsNum, annNum int) (*NewsPayload, error) {
	name, news, err := fetchNewsItems(ctx, code, newsNum)
	if err != nil {
		return nil, err
	}
	announcements, err := fetchAnnouncements(ctx, code, annNum)
	if err != nil {
		return nil, err
	}
	return &NewsPayload{
		Code:          code,
		Name:          name,
		News:          news,
		Announcements: announcements,
		Note:          "数据来源：东方财富新闻搜索 + 公告公开接口",
	}, nil
}
