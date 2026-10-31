# 前端 API

client.ts 仅在 Next.js 服务端请求 Go，通过 API_BASE_URL 配置地址。generated.ts 根据 docs/openapi.yaml 生成，用于请求响应类型。

根目录运行 make generate-api 更新类型。具体项目查询和展示配置合并在 features/projects/api.ts，前端不再请求 GitHub。
