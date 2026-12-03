<!--
  本文件为对外代理接口文档唯一源文件（类 MDX 格式：标准 Markdown + Vue 组件标签）。
  修改后重新构建即可生效（开发模式 make dev-ui 保存即实时刷新）。

  支持的组件标签（内部均可继续写标准 Markdown、表格、围栏代码块）：
    1. 接口路径栏（自闭合）：
       <ApiCall method="POST" path="/proxy/:provider/openai/v1/chat/completions" />
    2. 多协议标签页（支持嵌套任意 Markdown / 组件）：
       <Tabs>
         <Tab title="标签名 1">
           ...Markdown 内容...
         </Tab>
         <Tab title="标签名 2">
           ...Markdown 内容...
         </Tab>
       </Tabs>
    3. 彩色提示框（type 可选 info | tip | warning | danger）：
       <Tip type="info" title="可选标题">
         提示内容，支持 **加粗** 和 `行内代码`
       </Tip>
    4. 代码块：直接写标准 Markdown 围栏 ```bash ... ``` 即可自动渲染为带复制按钮的代码卡片。
    5. 占位变量：{{ORIGIN}} 会自动替换为当前站点访问地址。
-->

# 代理接口文档

本网关提供统一的 AI 接口代理入口，分为**大语言模型调用**与**视频生成调用**两类接口。调用时将请求发送至网关地址，并携带本平台签发的 API Key 即可。

## 通用说明

- **鉴权方式**：通过请求头 `Authorization: Bearer <YOUR_API_KEY>` 携带本平台签发的 API Key（调用 Anthropic 协议时也支持 `x-api-key: <YOUR_API_KEY>`）。
- **Path 变量说明**
| 变量 | 说明 |
| --- | --- |
| `:provider` | 服务商标识（由管理员在后台配置，如 `openai`、`deepseek` 等），决定请求转发到哪个上游 |
| `:format` | 协议格式，可选 `openai`、`openai-responses`、`anthropic`，决定鉴权头与返回列表的协议格式 |

---

## 一、大语言模型调用

### 1. 对话与文本生成

<Tabs>
  <Tab title="OpenAI Chat">
    <ApiCall method="POST" path="/proxy/:provider/openai/v1/chat/completions" />

    ```bash
    curl {{ORIGIN}}/proxy/<provider>/openai/v1/chat/completions \
      -H "Authorization: Bearer <YOUR_API_KEY>" \
      -H "Content-Type: application/json" \
      -d '{
        "model": "<model>",
        "messages": [
          { "role": "user", "content": "你好" }
        ],
        "stream": false
      }'
    ```
  </Tab>

  <Tab title="Anthropic Messages">
    <ApiCall method="POST" path="/proxy/:provider/anthropic/v1/messages" />

    ```bash
    curl {{ORIGIN}}/proxy/<provider>/anthropic/v1/messages \
      -H "x-api-key: <YOUR_API_KEY>" \
      -H "Content-Type: application/json" \
      -d '{
        "model": "<model>",
        "max_tokens": 1024,
        "messages": [
          { "role": "user", "content": "你好" }
        ]
      }'
    ```
  </Tab>

  <Tab title="OpenAI Responses">
    <ApiCall method="POST" path="/proxy/:provider/openai-responses/v1/responses" />

    ```bash
    curl {{ORIGIN}}/proxy/<provider>/openai-responses/v1/responses \
      -H "Authorization: Bearer <YOUR_API_KEY>" \
      -H "Content-Type: application/json" \
      -d '{
        "model": "<model>",
        "input": "你好",
        "stream": false
      }'
    ```
  </Tab>
</Tabs>

### 2. 获取可用模型列表

<ApiCall method="GET" path="/proxy/:provider/:format/v1/models" />

<Tip type="tip" title="说明">
  该接口由网关本地直接响应当前 API Key 可用的模型列表，不请求上游、不计费。
</Tip>

```bash
curl {{ORIGIN}}/proxy/<provider>/openai/v1/models \
  -H "Authorization: Bearer <YOUR_API_KEY>"
```

---

## 二、视频生成调用

面向异步任务型视频生成服务，分为**创建视频生成任务**与**获取视频任务状态**两个接口。

### 1. 创建视频生成任务

<ApiCall method="POST" path="/proxy/:provider/video/generation/v1/videos" />

```bash
curl -X POST {{ORIGIN}}/proxy/<provider>/video/generation/v1/videos \
  -H "Authorization: Bearer <YOUR_API_KEY>" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model>",
    "prompt": "A serene mountain lake at sunrise"
  }'
```

### 2. 获取视频任务状态

<ApiCall method="GET" path="/proxy/:provider/video/status/v1/video/generations/{taskId}" />

<Tip type="info" title="请求说明">
  用于轮询任务进度与结果，按目标视频服务商的状态查询协议传递路径与参数即可（仅校验 API Key，不校验模型与余额）。
</Tip>

**Path 变量说明**

| 变量 | 说明 |
| --- | --- |
| `{taskId}` | 创建视频生成任务时上游返回的任务 ID |

```bash
curl {{ORIGIN}}/proxy/<provider>/video/status/v1/video/generations/{taskId} \
  -H "Authorization: Bearer <YOUR_API_KEY>"
```

---

## 三、常见错误状态码

网关拦截请求时统一返回 `{"error": {"message": "..."}}`；已转发至上游的错误原样透传（上游失败不计费）。

| HTTP 状态码 | 说明 |
| --- | --- |
| `401` | 缺少或无效的 API Key，或账号已被禁用 |
| `402` | 账户余额不足或当前 API Key 额度已用尽 |
| `404` | 指定的 `:provider` 或模型不存在，或当前 API Key 无权访问该模型 |
| `5xx` | 上游服务异常或网关内部错误 |
