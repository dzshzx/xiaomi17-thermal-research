#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""webui_vd.py 里解析系统输出的几个纯函数的用例。不碰设备。"""
import importlib.util
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location('webui_vd', os.path.join(HERE, 'webui_vd.py'))
vd = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vd)

DISPLAYS = '''Displays:
  Display id 0: DisplayInfo{"内置屏幕", displayId 0, displayGroupId 0, FLAG_SECURE, FLAG_TRUSTED, real 1220 x 2656}
  Display id 12: DisplayInfo{"xtc-webui-accept", displayId 12, displayGroupId 1, FLAG_TRUSTED, FLAG_OWN_DISPLAY_GROUP, real 1220 x 2656}
'''
ACTIVITIES = '''Display #0 (activities from top to bottom):
    topResumedActivity=ActivityRecord{102584894 u0 tv.example.video/.DetailsActivity t27970}
  * Task{33d9347 #28010 type=standard A=10472:com.manager.app U=0 visible=false sz=2}
    * Hist  #1: ActivityRecord{228219368 u0 com.manager.app/.ui.webui.xyzActivity t28010}
      Intent { dat=ksu://webui?id=xiaomi17_charge_thermal&token=0123abcd flg=0x80000 xflg=0x4 cmp=com.manager.app/.ui.webui.xyzActivity }
    * Hist  #0: ActivityRecord{34666716 u0 com.manager.app/.ui.MainActivity t28010}
      Intent { act=android.intent.action.MAIN cat=[android.intent.category.LAUNCHER] flg=0x10200000 cmp=com.manager.app/.ui.MainActivity (has extras) }
Display #12 (activities from top to bottom):
    topResumedActivity=ActivityRecord{244327145 u0 com.manager.app/.ui.webui.xyzActivity t28022}
'''


INPUT = '''      1: name=f89053f MiuiTaskbarNavWindow_21, id=119877, displayId=21, inputConfig=NOT_FOCUSABLE | NOT_TOUCHABLE, miuiFlags=BOOST_RT, alpha=1, frame=[0,2655][0,2655], globalScale=1
      3: name=193b61b com.manager.app/com.manager.app.ui.webui.xyzActivity, id=119885, displayId=21, inputConfig=0x0, miuiFlags=BOOST_RT, alpha=1, frame=[363,129][1464,2527], globalScale=1
      7: name=5a5a5a5 com.manager.app/com.manager.app.ui.webui.xyzActivity, id=119001, displayId=0, inputConfig=0x0, miuiFlags=0x0, alpha=1, frame=[0,0][1220,2656], globalScale=1
      9: name=77aa001 com.manager.app/com.manager.app.ui.webui.xyzActivity, id=119990, displayId=22, inputConfig=NOT_VISIBLE, miuiFlags=0x0, alpha=1, frame=[0,0][1220,2656], globalScale=1
'''


def main():
    comp = 'com.manager.app/.ui.webui.xyzActivity'
    assert vd.window_frame(INPUT, 21, comp) == (363, 129, 1464, 2527)  # 进场动画中：区域还在缩放
    assert vd.window_frame(INPUT, 0, comp) == (0, 0, 1220, 2656)
    assert vd.window_frame(INPUT, 22, comp) is None  # 还不可见
    assert vd.window_frame(INPUT, 5, comp) is None
    assert vd.window_frame(INPUT, 0, 'com.manager.app/com.manager.app.ui.webui.xyzActivity') == (0, 0, 1220, 2656)

    assert vd.parse_display_id(DISPLAYS) == 12
    assert vd.parse_display_id(DISPLAYS, '别的名字') is None
    assert vd.parse_display_id('') is None

    assert vd.parse_webui_intent(ACTIVITIES, 'xiaomi17_charge_thermal') == (
        'com.manager.app/.ui.webui.xyzActivity', 'ksu://webui?id=xiaomi17_charge_thermal&token=0123abcd')
    assert vd.parse_webui_intent(ACTIVITIES, 'other_module') is None

    assert vd.top_activity(ACTIVITIES, 0) == 'tv.example.video/.DetailsActivity'
    assert vd.top_activity(ACTIVITIES, 12) == 'com.manager.app/.ui.webui.xyzActivity'
    assert vd.top_activity(ACTIVITIES, 5) == ''
    assert vd.top_activity('Display #7 (activities from top to bottom):\n  mFocusedApp=null\n', 7) == ''

    env = 'PATH=/system/bin\0ANDROID_ROOT=/system\0BOOTCLASSPATH=/apex/a.jar:/apex/b.jar\0ANDROID_DATA=it\'s\0OTHER=1\0'
    assert vd.parse_environ(env) == "export ANDROID_ROOT='/system'; export BOOTCLASSPATH='/apex/a.jar:/apex/b.jar'"

    assert vd.parse_size_density('Physical size: 1220x2656\nOverride size: 1080x2400\n', 'Physical density: 520\n') == (1220, 2656, 520)
    try:
        vd.parse_size_density('', '')
    except vd.VdError:
        pass
    else:
        raise AssertionError('读不到尺寸时应报错')

    assert vd.mask('dat=ksu://webui?id=m&token=0123abcd flg') == 'dat=ksu://webui?id=m&token=… flg'
    print('test_webui_vd: ALL PASS')
    return 0


if __name__ == '__main__':
    sys.exit(main())
