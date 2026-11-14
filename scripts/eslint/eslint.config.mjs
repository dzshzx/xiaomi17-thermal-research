// scripts/lint.sh 逐个文件检查页面脚本与 Node 测试脚本用的配置。函数认知复杂度不在这里查，由 lint.sh 用 Biome 按 biome.json 查。
import js from '@eslint/js';
import globals from 'globals';

export default [
  // 行内 eslint-disable 注释不生效：要放宽只能改本文件。
  { linterOptions: { noInlineConfig: true } },
  js.configs.recommended,
  {
    // 页面脚本由 index.html 以经典脚本依次加载，顶层声明共享全局作用域。逐个文件看不到别的文件里的
    // 声明，所以未定义与未使用两条规则不在这里查，由 eslint.concat.config.mjs 在拼成一份后查。
    files: ['module/v3/webroot/*.js'],
    languageOptions: { ecmaVersion: 2022, sourceType: 'script', globals: globals.browser },
    rules: { 'no-undef': 'off', 'no-unused-vars': 'off' },
  },
  {
    files: ['scripts/*.js'],
    languageOptions: { ecmaVersion: 2022, sourceType: 'commonjs', globals: globals.node },
  },
];
