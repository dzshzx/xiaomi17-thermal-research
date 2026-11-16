package webuivd

// Cases of the functions that parse system output. No device is touched.

import (
	"errors"
	"testing"
)

const displays = `Displays:
  Display id 0: DisplayInfo{"内置屏幕", displayId 0, displayGroupId 0, FLAG_SECURE, FLAG_TRUSTED, real 1220 x 2656}
  Display id 12: DisplayInfo{"xtc-webui-accept", displayId 12, displayGroupId 1, FLAG_TRUSTED, FLAG_OWN_DISPLAY_GROUP, real 1220 x 2656}
`

const acts = `Display #0 (activities from top to bottom):
    topResumedActivity=ActivityRecord{102584894 u0 tv.example.video/.DetailsActivity t27970}
  * Task{33d9347 #28010 type=standard A=10472:com.manager.app U=0 visible=false sz=2}
    * Hist  #1: ActivityRecord{228219368 u0 com.manager.app/.ui.webui.xyzActivity t28010}
      Intent { dat=ksu://webui?id=xiaomi17_charge_thermal&token=0123abcd flg=0x80000 xflg=0x4 cmp=com.manager.app/.ui.webui.xyzActivity }
    * Hist  #0: ActivityRecord{34666716 u0 com.manager.app/.ui.MainActivity t28010}
      Intent { act=android.intent.action.MAIN cat=[android.intent.category.LAUNCHER] flg=0x10200000 cmp=com.manager.app/.ui.MainActivity (has extras) }
Display #12 (activities from top to bottom):
    topResumedActivity=ActivityRecord{244327145 u0 com.manager.app/.ui.webui.xyzActivity t28022}
`

const input = `      1: name=f89053f MiuiTaskbarNavWindow_21, id=119877, displayId=21, inputConfig=NOT_FOCUSABLE | NOT_TOUCHABLE, miuiFlags=BOOST_RT, alpha=1, frame=[0,2655][0,2655], globalScale=1
      3: name=193b61b com.manager.app/com.manager.app.ui.webui.xyzActivity, id=119885, displayId=21, inputConfig=0x0, miuiFlags=BOOST_RT, alpha=1, frame=[363,129][1464,2527], globalScale=1
      7: name=5a5a5a5 com.manager.app/com.manager.app.ui.webui.xyzActivity, id=119001, displayId=0, inputConfig=0x0, miuiFlags=0x0, alpha=1, frame=[0,0][1220,2656], globalScale=1
      9: name=77aa001 com.manager.app/com.manager.app.ui.webui.xyzActivity, id=119990, displayId=22, inputConfig=NOT_VISIBLE, miuiFlags=0x0, alpha=1, frame=[0,0][1220,2656], globalScale=1
`

func frame(t *testing.T, did int, comp string) (Frame, bool) {
	t.Helper()
	return windowFrame(input, did, comp)
}

func TestWebUIVD(t *testing.T) {
	comp := "com.manager.app/.ui.webui.xyzActivity"
	if f, ok := frame(t, 21, comp); !ok || f != (Frame{363, 129, 1464, 2527}) { // entry animation: the area still scales
		t.Errorf("display 21: %v %v", f, ok)
	}
	if f, ok := frame(t, 0, comp); !ok || f != (Frame{0, 0, 1220, 2656}) {
		t.Errorf("display 0: %v %v", f, ok)
	}
	if _, ok := frame(t, 22, comp); ok { // not visible yet
		t.Error("display 22 should be absent")
	}
	if _, ok := frame(t, 5, comp); ok {
		t.Error("display 5 should be absent")
	}
	if f, ok := frame(t, 0, "com.manager.app/com.manager.app.ui.webui.xyzActivity"); !ok || f != (Frame{0, 0, 1220, 2656}) {
		t.Errorf("full component name: %v %v", f, ok)
	}

	if id, ok := parseDisplayID(displays, displayName); !ok || id != 12 {
		t.Errorf("display id: %d %v", id, ok)
	}
	if _, ok := parseDisplayID(displays, "别的名字"); ok {
		t.Error("other name should be absent")
	}
	if _, ok := parseDisplayID("", displayName); ok {
		t.Error("empty output should be absent")
	}

	if c, d, ok := parseWebUIIntent(acts, "xiaomi17_charge_thermal"); !ok || c != comp || d != "ksu://webui?id=xiaomi17_charge_thermal&token=0123abcd" {
		t.Errorf("intent: %q %q %v", c, d, ok)
	}
	if _, _, ok := parseWebUIIntent(acts, "other_module"); ok {
		t.Error("other module should be absent")
	}

	for _, c := range []struct {
		text string
		id   int
		want string
	}{
		{acts, 0, "tv.example.video/.DetailsActivity"},
		{acts, 12, comp},
		{acts, 5, ""},
		{"Display #7 (activities from top to bottom):\n  mFocusedApp=null\n", 7, ""},
	} {
		if got := topActivity(c.text, c.id); got != c.want {
			t.Errorf("top activity of %d: %q", c.id, got)
		}
	}

	env := "PATH=/system/bin\x00ANDROID_ROOT=/system\x00BOOTCLASSPATH=/apex/a.jar:/apex/b.jar\x00ANDROID_DATA=it's\x00OTHER=1\x00"
	if got := parseEnviron(env); got != "export ANDROID_ROOT='/system'; export BOOTCLASSPATH='/apex/a.jar:/apex/b.jar'" {
		t.Errorf("environ: %q", got)
	}

	if w, h, d, err := parseSizeDensity("Physical size: 1220x2656\nOverride size: 1080x2400\n", "Physical density: 520\n"); err != nil || w != 1220 || h != 2656 || d != 520 {
		t.Errorf("size: %d %d %d %v", w, h, d, err)
	}
	var ve vdError
	if _, _, _, err := parseSizeDensity("", ""); !errors.As(err, &ve) {
		t.Error("读不到尺寸时应报错")
	}

	if got := mask("dat=ksu://webui?id=m&token=0123abcd flg"); got != "dat=ksu://webui?id=m&token=… flg" {
		t.Errorf("mask: %q", got)
	}
}
