# ScopeLite 开发约定

## Git / 发布

- 远程：`origin` = `https://github.com/peter17919/scopelite.git`，主分支 `main`。
- 当前 clone 的 GitHub 凭据已保存在 `.git/github-credentials`（权限 600），通过仓库级 `credential.helper` 使用；不要提交该文件或把 token 写进源码、README、日志。
- 完成本地开发后，默认执行 **提交并 push**，无需用户再次提醒：
  1. 运行相关测试：`go test ./...`，涉及前端时 `cd web && npm run build`；需要时运行 `e2e/check-*.mjs`。
  2. `git status` 检查暂存内容，确保 `data/`、`recovery/`、`dist/`、`*.db`、日志、token 等未进入提交。
  3. `git add -A && git commit -m "<描述本次改动>"`
  4. `git push origin main`
- 如果 push 失败（网络/权限），保留本地提交并明确报告错误；不要强推或改写远程历史。
- 不要自动提交未完成的实验性改动；开发完成、测试通过后再提交。
