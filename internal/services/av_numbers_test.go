package services

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestAVCatalogueSerials(t *testing.T) {
	for _, code := range []string{
		"259LUXU-1901", "259LUXU-1903", "259LUXU-1904", "259LUXU-1907", "259LUXU-1908",
		"3DSVR-1912", "LUXU-1900", "LUXU-1901", "LUXU-1902", "MLW-2004",
		"HODV-21985", "HODV-22019", "HODV-22052", "HODV-22069",
		"GETCHU-4035780", "GETCHU-4038538",
	} {
		t.Run(code, func(t *testing.T) {
			key := code
			if strings.HasPrefix(code, "LUXU-") {
				key = "259" + code
			}
			for _, raw := range []string{code, "example.com@" + strings.ToLower(code) + "_1080p.mp4"} {
				if original, got := OriginalAVCode(raw), RecognizeAVCode(raw); original != code || got != key {
					t.Errorf("%q 的原号及查重键为 %q、%q，期望 %q、%q", raw, original, got, code, key)
				}
			}
		})
	}
}

func TestAVCatalogueSerialBoundaries(t *testing.T) {
	for _, tc := range []struct{ input, original, key string }{
		{"Movie 2024.mp4", "", ""},
		{"Film-1998.1080p.mp4", "", ""},
		{"ABC001_2024.720p.mp4", "ABC-001", "ABC-1"},
		{"Trailer_2024-02-30.mp4", "", ""},
		{"PART-22019.mp4", "", ""},
		{"HODV-22020.mp4", "HODV-22020", "HODV-22020"},
		{"www.98t.la@www.98t.la@HODV-22052_restored.mp4", "HODV-22052", "HODV-22052"},
		{"259LUXU-1901 示例TV 1888", "259LUXU-1901", "259LUXU-1901"},
		{"259LUXU-1901 示例TV-1888", "", ""},
		{"259LUXU-1901 TV 1888", "", ""},
		{"ABC-123@HODV-22052.mp4", "", ""},
		{"getchu4035781.mp4", "GETCHU-4035781", "GETCHU-4035781"},
		{"GETCHU-40357801.mp4", "", ""},
		{"Movie-1234567.mp4", "", ""},
		{"LUXU-013", "LUXU-013", "LUXU-13"},
		{"MLW-2004_ABC-123.mp4", "", ""},
		{"GETCHU-4035780_ABC-123.mp4", "", ""},
		{"MESU-001(GETCHU-4035780).mp4", "", ""},
		{"GETCHU-4038538(HRM-009).mp4", "", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			if orig, key := OriginalAVCode(tc.input), RecognizeAVCode(tc.input); orig != tc.original || key != tc.key {
				t.Errorf("原号及查重键为 %q、%q，期望 %q、%q", orig, key, tc.original, tc.key)
			}
		})
	}
}

func TestAVNumberLTXSourceSuffix(t *testing.T) {
	for _, tc := range []struct {
		input, original, key string
		ambiguous            bool
	}{
		{"【NMSL-028】【JA0.13.0-LTX/D】【6.5G】【有水印】.mp4", "NMSL-028", "NMSL-28", false},
		{"目录/ABC-001【JA0.13.0-LTX/D】XYZ-456.mp4", "", "", true},
		{"ABC-001【JA0.13.0】.mp4", "", "", true},
		{"JA0-13.mp4", "JA0-13", "JA0-13", false},
		{"IPX-553_LTX_60FPS.VFI_98T.mp4", "IPX-553", "IPX-553", false},
		{"www.98T.la@abc-001_ltx_98t.MKV", "ABC-001", "ABC-1", false},
		{"ABC-001-LTX-98T.mp4", "ABC-001", "ABC-1", false},
		{"ABC-001-LTX-BD-98T.mp4", "ABC-001", "ABC-1", false},
		{"ABC-001_LTX_60FPS_98T.mp4", "ABC-001", "ABC-1", false},
		{"010115_001_LTX_98T.mp4", "010115_001", "010115_001", false},
		{"ABC-001_LTX_98T", "ABC-001", "ABC-1", false},
		{"ABC-98T.mp4", "ABC-98T", "ABC-98T", false},
		{"VFI-98T", "VFI-98T", "VFI-98T", false},
		{"ABC-001_XYZ-456_LTX_60FPS.VFI_98T.mp4", "", "", true},
		{"ABC-001_XYZ-98T.mp4", "", "", true},
		{"ABC-001_LTX_XYZ-98T.mp4", "", "", true},
		{"ABC-001_LTX_98T_XYZ-456.mp4", "", "", true},
		{"ABC-001_LTX_98T.XY99", "", "", true},
		{"ABC-001_LTX_99T.mp4", "", "", true},
	} {
		t.Run(tc.input, func(t *testing.T) {
			orig, key, ambiguous := OriginalAVCode(tc.input), RecognizeAVCode(tc.input), AmbiguousAVCode(tc.input)
			if orig != tc.original || key != tc.key || ambiguous != tc.ambiguous {
				t.Errorf("原号 %q，查重键 %q，冲突 %v", orig, key, ambiguous)
			}
		})
	}
}

func TestAVNumberOriginalAndProfileKey(t *testing.T) {
	for _, tc := range []struct{ input, original, key string }{
		{"avfan09.com@SONE-573_restored_wm.mp4", "SONE-573", "SONE-573"},
		{"avfan09.com@ABC-123_XYZ-456.mp4", "", ""},
		{"ABC-123@XYZ-456.mp4", "", ""},
		{"ABC-001_2024-03-10.1080p.mp4", "ABC-001", "ABC-1"},
		{"X-Art_24_02_29_1080p.mp4", "X-ART_24_02_29", "X-ART.2024.02.29"},
		{"X-Art_2024_02_29_1080p.mp4", "X-ART_2024_02_29", "X-ART.2024.02.29"},
		{"T28123.mp4", "T28-123", "T28-123"},
		{"T28-123.mp4", "T28-123", "T28-123"},
		{"ABC-001_ABC-123.mp4", "", ""},
		{"300MIUM0002.mkv", "300MIUM-0002", "300MIUM-2"},
		{"2024-02-29 - ABC-001.mkv", "ABC-001", "ABC-1"},
		{"abc-001-1080p-HEVC-10bit-CD02.mkv", "ABC-001", "ABC-1"},
		{"ABC-001.mp4", "ABC-001", "ABC-1"},
		{"ABC001_1080p.mkv", "ABC-001", "ABC-1"},
		{"ABC001_2024-03-10.mp4", "ABC-001", "ABC-1"},
		{"abc_001-中文字幕-CD1.2160p.mkv", "ABC-001", "ABC-1"},
		{"259LUXU-013.mkv", "259LUXU-013", "259LUXU-13"},
		{"390jac079 -4K", "390JAC-079", "390JAC-79"},
		{"c:\\abc-001\\fc2_ppv_123456.mp4", "FC2-PPV-123456", "FC2-123456"},
		{"FC2-1234567", "FC2-1234567", "FC2-1234567"},
		{"HEYZO-0123", "HEYZO-0123", "HEYZO-0123"},
		{"R18-292", "R18-292", "R18-292"},
		{"010115_001.mkv", "010115_001", "010115_001"},
		{"010115-001.mkv", "010115-001", "010115-001"},
		{"X-Art.24.02.29.1080p.mp4", "X-ART.24.02.29", "X-ART.2024.02.29"},
		{"Studio.2023.02.29.mp4", "", ""},
		{"abc-001 ABC-01", "", ""},
		{"abc-001 XYZ_003", "", ""},
		{"2024.12.01.1080p.mp4", "", ""},
		{"movie 2024.mp4", "", ""},
		{"abc-123 CD02 part-02 x265 HEVC-10bit.mkv", "ABC-123", "ABC-123"},
		{"ABC-1", "ABC-1", "ABC-1"},
	} {
		if orig, key := OriginalAVCode(tc.input), RecognizeAVCode(tc.input); orig != tc.original || key != tc.key {
			t.Errorf("%q => (%q,%q), want (%q,%q)", tc.input, orig, key, tc.original, tc.key)
		}
	}
	if got := extractAVCode("ABC-001"); got != "ABC-001" {
		t.Fatalf("站点返回的原号不应截断为 %q", got)
	}
}

func TestAVNumberSiteVariants(t *testing.T) {
	for _, tc := range []struct {
		site, input string
		wanted      []string
	}{
		{"javdb", "X-Art_24_02_29", []string{"X-ART_24_02_29", "X-ART_2024_02_29"}},
		{"javdb", "X-Art-2024-02-29", []string{"X-ART-2024-02-29", "X-ART-24-02-29"}},
		{"javbus", "390jac-079.mp4", []string{"390JAC-079", "JAC-079"}},
		{"jav321", "MIUM-009", []string{"MIUM-009", "300MIUM-009"}},
		{"javdb", "FC2_PPV_123456", []string{"FC2-PPV-123456", "FC2-123456"}},
		{"javdb", "FC2-123456", []string{"FC2-123456", "FC2-PPV-123456"}},
		{"javdb", "X-Art.24.02.29", []string{"X-ART.24.02.29", "X-ART.2024.02.29"}},
		{"javdb", "ABC-001", []string{"ABC-001"}},
	} {
		q := AVSearchQueriesForSite(tc.site, tc.input, RecognizeAVCode(tc.input))
		if len(q) < len(tc.wanted) || !slices.Equal(q[:len(tc.wanted)], tc.wanted) {
			t.Errorf("%s %q: %v want prefix %v", tc.site, tc.input, q, tc.wanted)
		}
		for i, v := range q {
			if v == "" || slices.Contains(q[:i], v) || v == "ABC-1" {
				t.Errorf("变体不应为空、重复或丢失位数: %v", q)
			}
		}
	}
}

func TestAVNumberSelection(t *testing.T) {
	for _, tc := range []struct {
		query string
		found []string
		want  []int
	}{
		{"JAC-079", []string{"390JAC-079", "JAC079", "JAC-079"}, []int{1, 2}},
		{"JAC-079", []string{"390JAC-079", "200JAC-079"}, nil},
		{"JAC-079", []string{"390JAC-079", "JAC-0799"}, []int{0}},
		{"390JAC-079", []string{"200JAC-079", "JAC-079"}, []int{1}},
		{"ABC-001", []string{"ABC-1", "ABC-001 title", "ABC-0010", ""}, nil},
		{"010115-001", []string{"010115_001", "0101150-01", "010115001"}, []int{2}},
		{"FC2-PPV-123456", []string{"fc2_123456", "FC2-1234567"}, []int{0}},
		{"X-Art.24.02.29", []string{"xart.2024-02-29", "Other.2024-02-29"}, []int{0}},
		{"ABC-001", []string{"", "----"}, nil},
	} {
		var hits []avScrapeCandidate
		for i, item := range tc.found {
			hits = append(hits, avScrapeCandidate{Code: item, ExternalID: strconv.Itoa(i)})
		}
		reviewed := avEvidence(hits, tc.query)
		var got []int
		if avReviewReason(reviewed) == "" {
			for _, hit := range reviewed {
				index, _ := strconv.Atoi(hit.ExternalID)
				got = append(got, index)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s %v => %v, want %v", tc.query, tc.found, got, tc.want)
		}
	}
}

func TestAmbiguousAVCode(t *testing.T) {
	for value, want := range map[string]bool{
		"ABC_001_XYZ_002.mp4": true, "ABC-001 ABC-01.mkv": true, "ABC-001_ABC001.mkv": false, "fc2-ppv-123456_FC2_123456.mkv": false,
		"/abc-001/XYZ-002.mkv": false, "ABC-001-1080p-CD2.mkv": false, "无番号.mp4": false, "300MIUM-001_200MIUM-001": true,
	} {
		if got := AmbiguousAVCode(value); got != want {
			t.Errorf("%s: got %v, want %v", value, got, want)
		}
	}
}

func TestAVNumberCategory(t *testing.T) {
	for input, want := range map[string]string{
		"ABC-12345":                avSiteCategoryJapanese,
		"010115-001":               avSiteCategoryJapanese,
		"FC2-PPV-1234567":          avSiteCategoryFC2,
		"fc2_123456.mkv":           avSiteCategoryFC2,
		"123456":                   avSiteCategoryFC2,
		"X-Art.24.02.29":           avSiteCategoryWestern,
		"X-Art.24.02.29.1080p.mp4": avSiteCategoryWestern,
	} {
		if got := detectAVSiteCategory(input); got != want {
			t.Errorf("%q 推断类别 %s，预期 %s", input, got, want)
		}
	}
}
