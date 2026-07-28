# Project Map Runtime 技能

## API

- `GET /v1/project-map`：给 Studio 或调用方读取完整项目地图与 Git 状态。
- `GET /v1/project-map/context`：给 AI 或智能体读取执行顺序、项目真相、任务和证据。
- `kernel validate-project-map <file>`：本地校验项目地图。
- `kernel inspect-project <file>`：输出同一份项目地图与 Git 证据。

## AI 工作约束

收到任务后，先读取 `/v1/project-map/context` 或对应 JSON 文件。输出必须明确：

1. 当前任务 ID。
2. 已确认的真相源和能力入口。
3. 允许修改的范围。
4. 验收与证据命令。
5. Git 交付状态。

Project Map 是项目级唯一真相；领域系统内部的数据库、服务和命令仍由各宿主项目拥有。
