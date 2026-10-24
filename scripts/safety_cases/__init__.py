"""test_safety.py 的夹具与用例表。

fixture.py 从真实 run.sh、customize.sh、ctl.sh 截取被测片段；cases_01.py、cases_02.py
按原有顺序分两段存放用例（顺序有意义：用例之间共用 $WTR.d 等临时目录，前面的 ctl 用例
依赖配置文件尚未写入）。test_safety.py 依次拼接两段并执行。
"""
