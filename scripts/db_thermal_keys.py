#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import sqlite3, os, json

d = '/data/local/tmp/thermal_work/pk/db'
con = sqlite3.connect('file:%s?mode=ro' % os.path.join(d, 'user_configure.db'), uri=True)
cur = con.cursor()

keys = [
 'thermal_setting_is_cloud_control', 'thermal_system_ipa_config_is_cloud_control',
 'thermal_setting_update_version', 'thermal_enhance_mode_enable',
 'thermal_scenario_config_enable', 'thermal_scenario_config_enable_params',
 'thermal_IECtest_config_enable', 'thermal_IECtest_config_enable_params',
 'thermal_IECtest_config_enable_params2',
 'thermal_collector_version', 'thermal_collector_compound_scenarios',
 'thermal_common', 'thermal_deadlock_info',
 'thermal_iec_monitor_persistence_battery_state',
 'thermal_sptm_config_enable', 'thermal_sptm_config_enable_params',
 'thermal_videochat_config_enable', 'thermal_videochat_config_enable_params2',
 'bcas_group', 'thermal_group', 'thermal_camera_group_activities',
 'default_power_mode', 'power_mode_optimization',
]

for k in keys:
    row = cur.execute("SELECT value FROM misc WHERE name=?", (k,)).fetchone()
    if not row:
        print("\n### %s  （不存在）" % k); continue
    v = str(row[0])
    print("\n### %s   (len=%d)" % (k, len(v)))
    print(v)
con.close()
