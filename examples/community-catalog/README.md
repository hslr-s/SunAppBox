# 社区应用索引模板

仅供独立索引仓库使用。将本目录内容复制到索引仓库根目录后，才会启用其中的定时工作流。光匣源码仓库不会运行这份模板。当前起始索引为空。 首次把模板推送到 main，或后续向 main 推送工作流文件、repositories.json 或 collect.py 的变更时，会自动采集。仅自动提交 catalog.json 不匹配触发路径，因此不会循环执行。

1. 应用作者使用公开仓库名 sunappbox-app-应用名，添加主题 sunappbox-app。将 app.json 和静态产物放入 publish 分支。
2. 对应 app.json 中的稳定三段版本创建 v版本 标签和正式 GitHub Release。把已构建的静态文件打成 sunappbox-app.zip 并上传为 Release 资产，压缩包内应有相同的有效 app.json。确保 GitHub API 为该资产返回 SHA256 digest。
3. 索引维护者审核是否加入 repositories.json 的 opt-in 清单，例如 "example/sunappbox-app-demo"。收录只检查元数据，不能代表安全审核。手动执行 python3 collect.py 或启用模板工作流。
4. 将生成的 catalog.json 通过公开可读 HTTPS 托管，再配置 AppBox 服务的 APPBOX_STORE_CATALOG。用户端无需 GitHub 令牌。

采集器不会检出应用仓库或执行其中代码。它通过 GitHub API 查看公开仓库、主题、publish 清单及对应 Release。限流、缺字段、冲突、版本回退、同版换包和批量删除都会阻止生成并保留旧索引。下架需要维护者同时审核索引与 opt-in 清单的改动。独立仓库的 main 若禁止 Actions 直接写入，可手动运行生成器并走该仓库评审流程。工作流使用其短期 GitHub 令牌读取公开元数据及更新索引。
