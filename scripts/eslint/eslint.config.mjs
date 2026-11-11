// scripts/lint.sh 检查 Node 测试脚本用的配置。圈复杂度上限由 lint.sh 经 --rule 传入。
import js from '@eslint/js';
import globals from 'globals';

export default [
  // 行内 eslint-disable 注释不生效：要放宽只能改本文件。
  { linterOptions: { noInlineConfig: true } },
  js.configs.recommended,
  {
    files: ['scripts/*.js'],
    languageOptions: { ecmaVersion: 2022, sourceType: 'commonjs', globals: globals.node },
  },
];
