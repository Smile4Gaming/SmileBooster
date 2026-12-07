// Package nvdriver finds out whether NVIDIA has a newer GeForce driver than the
// one installed. It asks NVIDIA's own driver lookup (the one their download page
// uses) and only reads; it never downloads or installs anything.
package nvdriver

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	lookupURL = "https://www.nvidia.com/Download/API/lookupValueSearch.aspx?TypeID=3"
	ajaxURL   = "https://gfwsl.geforce.com/services_toolkit/services/com/nvidia/services/AjaxDriverService.php?func=DriverManualLookup" +
		"&psid=%d&pfid=%d&osID=57&languageCode=1033&beta=0&isWHQL=1&dltype=-1&dch=1&upCRD=0&sort1=0&numberOfResults=1"
	// a current GeForce family, used when the card's own name isn't in NVIDIA's list:
	// every RTX card gets the same Game Ready driver
	fallbackPSID, fallbackPFID = 131, 1067
)

// Driver is the newest driver NVIDIA offers.
type Driver struct {
	Version string `json:"version"` // 621.01
	Name    string `json:"name"`    // GeForce Game Ready Driver
	Date    string `json:"date"`
	Page    string `json:"page"` // official page with notes and the download button
}

// Product is a card in NVIDIA's list.
type Product struct {
	PSID, PFID int
}

var client = &http.Client{Timeout: 20 * time.Second}

func get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) SmileBooster")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("NVIDIA: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// cardName turns "NVIDIA GeForce RTX 3080 Ti" into "geforce rtx 3080 ti".
func cardName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "nvidia ")
	return strings.Join(strings.Fields(s), " ")
}

// parseLookup finds the card in NVIDIA's product list.
func parseLookup(b []byte, gpu string) (Product, bool) {
	var doc struct {
		Values []struct {
			ParentID string `xml:"ParentID,attr"`
			Name     string `xml:"Name"`
			Value    string `xml:"Value"`
		} `xml:"LookupValues>LookupValue"`
	}
	if xml.Unmarshal(b, &doc) != nil {
		return Product{}, false
	}
	want := cardName(gpu)
	for _, v := range doc.Values {
		if cardName(v.Name) == want {
			ps, e1 := strconv.Atoi(strings.TrimSpace(v.ParentID))
			pf, e2 := strconv.Atoi(strings.TrimSpace(v.Value))
			if e1 == nil && e2 == nil && ps > 0 && pf > 0 {
				return Product{ps, pf}, true
			}
		}
	}
	return Product{}, false
}

// FindProduct looks the card up in NVIDIA's list (or uses a current RTX family).
func FindProduct(ctx context.Context, gpu string) Product {
	if b, err := get(ctx, lookupURL); err == nil {
		if p, ok := parseLookup(b, gpu); ok {
			return p
		}
	}
	return Product{fallbackPSID, fallbackPFID}
}

func parseAjax(b []byte) (Driver, error) {
	var r struct {
		Success string `json:"Success"`
		IDS     []struct {
			DownloadInfo struct {
				Version         string `json:"Version"`
				Name            string `json:"Name"`
				ReleaseDateTime string `json:"ReleaseDateTime"`
				DetailsURL      string `json:"DetailsURL"`
				IsBeta          string `json:"IsBeta"`
			} `json:"downloadInfo"`
		} `json:"IDS"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return Driver{}, err
	}
	if len(r.IDS) == 0 || r.IDS[0].DownloadInfo.Version == "" {
		return Driver{}, errors.New("no driver in the answer")
	}
	d := r.IDS[0].DownloadInfo
	name := d.Name
	if u, err := urlUnescape(name); err == nil {
		name = u
	}
	page := d.DetailsURL
	if !strings.HasPrefix(page, "https://www.nvidia.com/") && !strings.HasPrefix(page, "https://nvidia.com/") {
		page = "https://www.nvidia.com/en-us/geforce/drivers/"
	}
	return Driver{Version: strings.TrimSpace(d.Version), Name: name, Date: d.ReleaseDateTime, Page: page}, nil
}

func urlUnescape(s string) (string, error) {
	if !strings.Contains(s, "%") {
		return s, nil
	}
	out := strings.Builder{}
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			n, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return s, err
			}
			out.WriteByte(byte(n))
			i += 2
			continue
		}
		out.WriteByte(s[i])
	}
	return out.String(), nil
}

// Latest asks NVIDIA for the newest Game Ready driver for this card family.
func Latest(ctx context.Context, p Product) (Driver, error) {
	b, err := get(ctx, fmt.Sprintf(ajaxURL, p.PSID, p.PFID))
	if err != nil {
		return Driver{}, err
	}
	return parseAjax(b)
}

var smiRx = regexp.MustCompile(`(\d{3,4})\.(\d{1,3})`)

// ParseSMI reads the version nvidia-smi prints ("581.57").
func ParseSMI(out string) string {
	if m := smiRx.FindStringSubmatch(out); m != nil {
		return m[1] + "." + m[2]
	}
	return ""
}

// FromWindowsVersion turns Windows' driver version ("32.0.15.8157") into
// NVIDIA's ("581.57"): the last five digits of the last two parts.
func FromWindowsVersion(v string) string {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) != 4 {
		return ""
	}
	digits := parts[2] + fmt.Sprintf("%04s", parts[3])
	digits = strings.ReplaceAll(digits, " ", "0")
	if len(digits) < 5 {
		return ""
	}
	d := digits[len(digits)-5:]
	major := strings.TrimLeft(d[:3], "0")
	return major + "." + d[3:]
}

// Newer reports whether driver a is newer than b ("621.01" > "581.57").
func Newer(a, b string) bool {
	pa, pb := strings.SplitN(a, ".", 2), strings.SplitN(b, ".", 2)
	if len(pa) != 2 || len(pb) != 2 {
		return false
	}
	ma, e1 := strconv.Atoi(pa[0])
	mb, e2 := strconv.Atoi(pb[0])
	na, e3 := strconv.Atoi(pa[1])
	nb, e4 := strconv.Atoi(pb[1])
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		return false
	}
	if ma != mb {
		return ma > mb
	}
	return na > nb
}
