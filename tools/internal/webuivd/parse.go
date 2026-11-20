// Package webuivd runs the module page on a background virtual display of the
// phone, so that webui-agent can operate and capture it while the phone's
// own screen stays free.
//
// Why: once the module page goes to the background, the system pauses its
// WebView and webui-agent cannot reach it; keeping the page in front ties up
// the phone. Following the open-source Eta project's virtual display (github.com/Mangi-11/Eta), a
// privileged process creates a trusted virtual display with its own focus
// that neither steals the main display's focus nor raises the keyboard
// (scripts/vdisplay/VdHold.java). On that display the page counts as shown,
// while the main display is used for other apps as usual.
//
// It runs in the phone's Debian (entering the Android side with sudo nsenter,
// which needs password-less sudo). The branch for running directly in an
// Android root shell is written but has not actually been run.
package webuivd

import (
	"regexp"
	"strconv"
	"strings"
)

// The functions in this file parse system output; webuivd_test.go covers them.

// parseDisplayID finds the display of that name in `cmd display get-displays`;
// ok is false when there is none.
func parseDisplayID(text, name string) (int, bool) {
	m := regexp.MustCompile(`Display id (\d+): DisplayInfo\{"` + regexp.QuoteMeta(name) + `"`).FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// parseWebUIIntent returns the component and data URL of the intent the
// manager used to open the module page, from `dumpsys activity activities`.
// The manager obfuscates the component name and the URL carries a token, so
// neither can be written down; both are copied from a page that is open.
func parseWebUIIntent(text, module string) (comp, data string, ok bool) {
	re := regexp.MustCompile(`Intent \{[^}]*dat=(ksu://webui\?id=` + regexp.QuoteMeta(module) + `[^ }]*)[^}]*cmp=([^ }]+)`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	return m[2], m[1], true
}

// envKeys are the variables app_process needs: a shell entered from Debian
// lacks them, so they are copied from system_server's environment.
var envKeys = []string{"ANDROID_ROOT", "ANDROID_DATA", "ANDROID_ART_ROOT", "ANDROID_I18N_ROOT", "ANDROID_TZDATA_ROOT", "ANDROID_STORAGE",
	"ANDROID_ASSETS", "BOOTCLASSPATH", "DEX2OATBOOTCLASSPATH", "SYSTEMSERVERCLASSPATH", "STANDALONE_SYSTEMSERVER_JARS"}

// parseEnviron picks the app_process variables out of /proc/<pid>/environ
// (NUL-separated) and joins them as sh export statements.
func parseEnviron(raw string) string {
	var out []string
	for _, item := range strings.Split(raw, "\x00") {
		key, value, sep := strings.Cut(item, "=")
		if sep && contains(envKeys, key) && !strings.Contains(value, "'") {
			out = append(out, "export "+key+"='"+value+"'")
		}
	}
	return strings.Join(out, "; ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var (
	sizeRE    = regexp.MustCompile(`Physical size: (\d+)x(\d+)`)
	densityRE = regexp.MustCompile(`Physical density: (\d+)`)
)

// parseSizeDensity returns the physical width, height and density from `wm
// size` and `wm density` (Override lines are ignored).
func parseSizeDensity(sizeText, densityText string) (w, h, dpi int, err error) {
	s := sizeRE.FindStringSubmatch(sizeText)
	d := densityRE.FindStringSubmatch(densityText)
	if s == nil || d == nil {
		return 0, 0, 0, vdErr("读不到实体屏的尺寸或密度")
	}
	w, _ = strconv.Atoi(s[1])
	h, _ = strconv.Atoi(s[2])
	dpi, _ = strconv.Atoi(d[1])
	return w, h, dpi, nil
}

var (
	displayHeadRE = regexp.MustCompile(`(?m)^Display #`)
	topResumedRE  = regexp.MustCompile(`topResumedActivity=ActivityRecord\{\S+ \S+ (\S+)`)
)

// topActivity is the front page (component) of one display in `dumpsys
// activity activities`; empty when the display has none.
func topActivity(text string, displayID int) string {
	start := regexp.MustCompile(`(?m)^Display #` + strconv.Itoa(displayID) + ` `).FindStringIndex(text)
	if start == nil {
		return ""
	}
	// The block runs to the next line that starts a display. The search starts
	// on the space that ends the header, so ^ cannot match at its first byte.
	block := text[start[0]:]
	from := start[1] - 1
	if next := displayHeadRE.FindStringIndex(text[from:]); next != nil {
		block = text[start[0] : from+next[0]]
	}
	m := topResumedRE.FindStringSubmatch(block)
	if m == nil {
		return ""
	}
	return m[1]
}

// Frame is a window's touch area: left, top, right, bottom.
type Frame [4]int

// windowFrame is the touch area of a page's window on one display in
// `dumpsys input`; ok is false when the window is absent or not visible yet.
// During the page's entry animation the area scales with it, and a tap
// there misses the matching spot of the page.
func windowFrame(text string, displayID int, comp string) (Frame, bool) {
	pkg, name, _ := strings.Cut(comp, "/")
	full := pkg + "/" + name
	if strings.HasPrefix(name, ".") {
		full = pkg + "/" + pkg + name
	}
	re := regexp.MustCompile(`name=\S+ ` + regexp.QuoteMeta(full) + `, id=\d+, displayId=` + strconv.Itoa(displayID) +
		`, inputConfig=([^,]*),.*?frame=\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]`)
	m := re.FindStringSubmatch(text)
	if m == nil || strings.Contains(m[1], "NOT_VISIBLE") {
		return Frame{}, false
	}
	var f Frame
	for i := range f {
		f[i], _ = strconv.Atoi(m[i+2])
	}
	return f, true
}

var tokenRE = regexp.MustCompile(`token=[0-9A-Za-z]+`)

// mask hides the token of a module page URL.
func mask(text string) string { return tokenRE.ReplaceAllString(text, "token=…") }
