package tooling

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const sdkRepository = "https://dl.google.com/android/repository/repository2-3.xml"

func Latest(ctx context.Context, kind string) (Spec, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return latest(ctx, kind, officialClient())
}

func metadata(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || !officialURL(u) {
		return nil, fmt.Errorf("版本清單來源不是 Google 官方 HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	r, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("官方版本查詢失敗：HTTP %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("官方版本資料超過上限")
	}
	return b, ctx.Err()
}

func latest(ctx context.Context, kind string, client *http.Client) (Spec, error) {
	s, err := Lookup(kind)
	if err != nil {
		return Spec{}, err
	}
	s.SHA256 = ""
	if kind == "adb" {
		b, err := metadata(ctx, client, sdkRepository, 8<<20)
		if err != nil {
			return Spec{}, err
		}
		var repo struct {
			Channels []struct {
				ID   string `xml:"id,attr"`
				Name string `xml:",chardata"`
			} `xml:"channel"`
			Packages []struct {
				Path       string `xml:"path,attr"`
				ChannelRef struct {
					Ref string `xml:"ref,attr"`
				} `xml:"channelRef"`
				Revision struct {
					Major   uint32 `xml:"major"`
					Minor   uint32 `xml:"minor"`
					Micro   uint32 `xml:"micro"`
					Preview uint32 `xml:"preview"`
				} `xml:"revision"`
				Archives []struct {
					OS       string `xml:"host-os"`
					Complete struct {
						Size     int64  `xml:"size"`
						URL      string `xml:"url"`
						Checksum struct {
							Type  string `xml:"type,attr"`
							Value string `xml:",chardata"`
						} `xml:"checksum"`
					} `xml:"complete"`
				} `xml:"archives>archive"`
			} `xml:"remotePackage"`
		}
		if err := xml.Unmarshal(b, &repo); err != nil {
			return Spec{}, err
		}
		stable := map[string]bool{}
		for _, c := range repo.Channels {
			stable[c.ID] = strings.TrimSpace(c.Name) == "stable"
		}
		var best [4]uint64
		found := false
		for _, p := range repo.Packages {
			if p.Path != "platform-tools" || !stable[p.ChannelRef.Ref] || p.Revision.Preview != 0 {
				continue
			}
			v := [4]uint64{uint64(p.Revision.Major), uint64(p.Revision.Minor), uint64(p.Revision.Micro), 0}
			for _, a := range p.Archives {
				if a.OS != "windows" || (found && !newer(v, best)) {
					continue
				}
				c := a.Complete
				if c.Size <= 0 || c.Size > maxDownload || c.Checksum.Type != "sha1" || !validHash(c.Checksum.Value, 40) || !safeArchiveName(c.URL) || strings.Contains(c.URL, "/") {
					return Spec{}, fmt.Errorf("官方 Windows 封裝或校驗資料無效")
				}
				best, found = v, true
				s.Version = fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
				s.URL = "https://dl.google.com/android/repository/" + c.URL
				s.Checksum, s.Algorithm, s.Size = strings.ToLower(strings.TrimSpace(c.Checksum.Value)), "SHA-1", c.Size
				s.versionMarker = "Version " + s.Version + "-"
			}
		}
		if !found {
			return Spec{}, fmt.Errorf("未找到 Windows ADB 穩定版")
		}
		return s, nil
	}
	return Spec{}, fmt.Errorf("不支援的工具")
}

func newer(a, b [4]uint64) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
func validHash(s string, n int) bool {
	s = strings.TrimSpace(s)
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
