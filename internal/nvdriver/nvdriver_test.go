package nvdriver

import "testing"

func TestParse(t *testing.T) {
	xmlDoc := `<?xml version="1.0" encoding="utf-8"?><LookupValueSearch><LookupValues>
<LookupValue ParentID="120"><Name>GeForce RTX 3080 Ti</Name><Value>964</Value></LookupValue>
<LookupValue ParentID="131"><Name>NVIDIA GeForce RTX 5090</Name><Value>1067</Value></LookupValue></LookupValues></LookupValueSearch>`
	if p, ok := parseLookup([]byte(xmlDoc), "NVIDIA GeForce RTX 3080 Ti"); !ok || p.PSID != 120 || p.PFID != 964 {
		t.Errorf("lookup: %+v %v", p, ok)
	}
	if _, ok := parseLookup([]byte(xmlDoc), "NVIDIA GeForce RTX 3080"); ok {
		t.Error("3080 must not match 3080 Ti")
	}
	js := `{"Success":"1","IDS":[{"downloadInfo":{"Success":"1","ID":"282412","Version":"621.01","Name":"GeForce%20Game%20Ready%20Driver","ReleaseDateTime":"Tue Nov 10, 2026","DetailsURL":"https://www.nvidia.com/en-us/drivers/details/282412/","DownloadURL":"https://us.download.nvidia.com/Windows/621.01/621.01-desktop-win10-win11-64bit-international-dch-whql.exe","IsBeta":"0"}}]}`
	d, err := parseAjax([]byte(js))
	if err != nil || d.Version != "621.01" || d.Name != "GeForce Game Ready Driver" || d.Page != "https://www.nvidia.com/en-us/drivers/details/282412/" {
		t.Errorf("ajax: %+v %v", d, err)
	}
	if _, err := parseAjax([]byte(`{"Success":"0","IDS":[]}`)); err == nil {
		t.Error("empty answer must fail")
	}
}

func TestVersions(t *testing.T) {
	if v := FromWindowsVersion("32.0.15.8157"); v != "581.57" {
		t.Errorf("windows version: %s", v)
	}
	if v := FromWindowsVersion("32.0.16.2101"); v != "621.01" {
		t.Errorf("windows version: %s", v)
	}
	if v := ParseSMI("581.57\r\n"); v != "581.57" {
		t.Errorf("smi: %s", v)
	}
	if !Newer("621.01", "581.57") || Newer("581.57", "581.57") || !Newer("581.60", "581.57") || Newer("x", "1.1") {
		t.Error("newer")
	}
}
