# Contract between UI, BFF (infergate-chat), orchestrator and gateway

    infergate-ui -> infergate-chat :3000 -> infergate-orchestrator :8090 -> infergate-lite :8080 -> Ollama, llama.cpp, sd-server :8082

The UI only talks to the BFF. UI dev server: :5173, proxying /v1 and /api to the BFF.

## POST /v1/agent/chat (orchestrator; BFF proxies it unchanged, unbuffered)

    {
      "model": "qwen3.5",                 // required, a chat model that supports tools
      "messages": [{"role": "user|assistant|system", "content": "..."}],   // required
      "location": {"lat": 0.0, "lon": 0.0},             // optional
      "image": {"model": "z-image-turbo", "size": "512x512", "seed": 1},   // optional, each field optional
      "temperature": 0.7,                 // optional
      "reasoning_effort": "none"          // optional
    }

Errors before the stream starts: HTTP 4xx/5xx, `{"error":{"message":"...","code":"..."}}`.

Otherwise 200 `text/event-stream`; each event is `data: <json>` with a `type`:

    {"type":"reasoning","content":"..."}
    {"type":"delta","content":"..."}
    {"type":"tool_status","id":"call_1","name":"generate_image|get_weather","status":"running|done|error","message":"..."}  // message optional
    {"type":"image","b64":"<PNG>","prompt":"...","seed":1,"size":"512x512"}
    {"type":"error","code":"...","message":"..."}
    {"type":"done"}

The stream ends with `data: [DONE]`. At most one image is generated per request.
Closing the connection cancels the work. The orchestrator is stateless.
To allow follow-ups, the client puts `[generated an image: <prompt> (seed N)]`
in the content of the assistant message that showed it.

## Other BFF routes (all exist today)

- `GET /v1/models` -> `{"data":[{"id":"...","type":"chat|image"}]}`
- `POST /v1/chat/completions`, `POST /v1/images/generations`: proxied to the gateway (used when an image model is picked directly).
- `GET /api/chats`, `GET|PUT|DELETE /api/chats/{id}`, `GET|PUT /api/chats/{id}/images/{name}.png`.
- A chat is `{id,title,model,system,updated_at,messages:[{role,content,reasoning?,image?,prompt?,seed?}]}`.
- The client saves chats and images. Incognito chats are never sent to `/api`.
