// scripts/check.sh 把页面脚本按 index.html 的加载顺序拼成一份后用的配置：只查未定义与未使用的名字。
// 报出的行号是拼接后的行号，按报出的名字去原文件里找。
import globals from 'globals';

export default [
  { linterOptions: { noInlineConfig: true } },
  {
    languageOptions: { ecmaVersion: 2022, sourceType: 'script', globals: globals.browser },
    rules: {
      'no-undef': 'error',
      // CONF_KEYS 在页面里没有读者，scripts/test_webui_units.js 拿它核对与 xtcd defaults 的配置项一致。
      // catch 里不用的异常变量不算：改成不带绑定的 catch 是页面语法改动。
      'no-unused-vars': ['error', { varsIgnorePattern: '^CONF_KEYS$', caughtErrors: 'none' }],
    },
  },
];
