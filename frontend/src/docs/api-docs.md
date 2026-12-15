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

本网关提供统一的 AI 接口代理入口，分为**大语言模型调用**、**视频生成调用**与**图片生成与编辑调用**三类接口。调用时将请求发送至网关地址，并携带本平台签发的 API Key 即可。

## 通用说明

- **鉴权方式**：通过请求头 `Authorization: Bearer <YOUR_API_KEY>` 携带本平台签发的 API Key（调用 Anthropic 协议时也支持 `x-api-key: <YOUR_API_KEY>`）。
- **路径白名单**：网关只接受下文列出的方法 + 完整路径；未登记的方法或路径（含未知 `:format`、错误子路径、未实现的 Gemini 协议）不会透传到上游，通常返回 `404 {"error":{"message":"not found"}}`，路径存在但方法不支持时为 `405`。
- **Path 变量说明**
| 变量 | 说明 |
| --- | --- |
| `:provider` | 服务商标识（由管理员在后台配置，如 `openai`、`deepseek` 等），决定请求转发到哪个上游 |
| `:format` | 协议格式段，当前支持 `openai`、`openai-responses`、`anthropic`，决定鉴权头与返回列表的协议格式 |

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

<ApiCall method="POST" path="/proxy/:provider/video-generation/v1/videos" />

```bash
curl -X POST {{ORIGIN}}/proxy/<provider>/video-generation/v1/videos \
  -H "Authorization: Bearer <YOUR_API_KEY>" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model>",
    "prompt": "A serene mountain lake at sunrise"
  }'
```

### 2. 获取视频任务状态

<ApiCall method="GET" path="/proxy/:provider/video-generation/v1/video/generations/{taskId}" />

<Tip type="info" title="请求说明">
  用于轮询任务进度与结果，按目标视频服务商的状态查询协议传递路径与参数即可（仅校验 API Key，不校验模型与余额）。
</Tip>

**Path 变量说明**

| 变量 | 说明 |
| --- | --- |
| `{taskId}` | 创建视频生成任务时上游返回的任务 ID |

```bash
curl {{ORIGIN}}/proxy/<provider>/video-generation/v1/video/generations/{taskId} \
  -H "Authorization: Bearer <YOUR_API_KEY>"
```

---

## 三、图片生成与编辑调用

面向 MiniMax H3 图片接口。生成与编辑各对应一个固定路径：`image-generation/v1/images/generations`（文生图）、`image-generation/v1/images/edits`（图片编辑）；未登记路径返回 404。仅支持 JSON 请求体。

### 1. 文生图

<ApiCall method="POST" path="/proxy/:provider/image-generation/v1/images/generations" />

```bash
curl -X POST {{ORIGIN}}/proxy/<provider>/image-generation/v1/images/generations \
  -H "Authorization: Bearer <YOUR_API_KEY>" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model>",
    "prompt": "一只橘猫趴在窗台上晒太阳，午后暖光，胶片质感",
    "size": "1024x1024",
    "n": 1,
    "response_format": "url"
  }'
```

### 2. 图片编辑

<ApiCall method="POST" path="/proxy/:provider/image-generation/v1/images/edits" />

```bash
curl -X POST {{ORIGIN}}/proxy/<provider>/image-generation/v1/images/edits \
  -H "Authorization: Bearer <YOUR_API_KEY>" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model>",
    "prompt": "把图1里的猫换成图2里的柴犬，保持背景不变",
    "images": [
      {"image_url": "https://example.com/cat.jpg"},
      {"image_url": "https://example.com/dog.png"}
    ],
    "n": 1,
    "response_format": "url"
  }'
```

<Tip type="warning" title="调用限制">
  仅支持 JSON 请求体（不支持 OpenAI SDK 的 multipart 文件上传），参考图请用公网 URL、`mm_file://` 或 `data:` URI；单请求 body 上限 100 MB。图片生成耗时可能接近 600 秒，客户端超时请设置不低于 600 秒；接口非幂等，超时或重试会重复生成与计费，请关闭 SDK 自动重试。返回的图片 URL 约 24 小时有效，请及时下载保存。
</Tip>

<Tip type="info" title="计费">
  按上游响应里的 token 用量计费（流式取 `completed` 事件）；响应没有用量时网关不记录、不计费。
</Tip>

## 四、常见错误状态码

网关拦截请求时统一返回 `{"error": {"message": "..."}}`；已转发至上游的错误原样透传（上游失败不计费）。

| HTTP 状态码 | 说明 |
| --- | --- |
| `401` | 缺少或无效的 API Key，或账号已被禁用 |
| `402` | 账户余额不足或当前 API Key 额度已用尽 |
| `404` | 请求路径未登记，或指定的 `:provider` 或模型不存在，或当前 API Key 无权访问该模型 |
| `5xx` | 上游服务异常或网关内部错误 |
