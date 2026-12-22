// /.well-known/search —— Agent 搜索端点（Gridea Pro 生成，请勿手改，重新渲染会覆盖）
//
// 接口形状对齐 Cloudflare Search for Agents：
//   GET  /.well-known/search?q=<query>[&limit=1..10]
//   POST 同路径，body 为纯文本或 JSON {"q": "..."}，支持 QUERY 的平台也可以使用该方法
// 返回 Markdown 原文片段与出处链接（关键词检索：中文 bigram + 英文词，
// 标题/描述/标签/分类加权，同一文档最多 2 个片段），不是 AI 生成的答案。
// 索引为同站静态文件 /search-index.json，由 Gridea Pro 每次渲染时重新生成。
// Cloudflare Pages、Workers 与 EdgeOne 共用此处理器。

function tokenize(s) {
  const out = new Set();
  const lower = (s || "").toLowerCase();
  for (const w of lower.match(/[a-z0-9][a-z0-9._+-]{1,}/g) || []) out.add(w);
  for (const run of lower.match(/[一-鿿]+/g) || []) {
    if (run.length === 1) out.add(run);
    for (let i = 0; i + 1 < run.length; i++) out.add(run.slice(i, i + 2));
  }
  return [...out];
}

function countHits(haystack, tokens) {
  const h = (haystack || "").toLowerCase();
  let score = 0;
  for (const t of tokens) {
    let idx = 0, c = 0;
    while (c < 5 && (idx = h.indexOf(t, idx)) !== -1) { c++; idx += t.length; }
    score += c;
  }
  return score;
}

function md(body, status = 200) {
  return new Response(body, {
    status,
    headers: {
      "content-type": "text/markdown; charset=utf-8",
      "access-control-allow-origin": "*",
      "cache-control": status === 200 ? "public, max-age=300" : "no-store",
    },
  });
}

function linkText(s) {
  return String(s || "").replace(/[\[\]]/g, " ").replace(/\s+/g, " ").trim();
}

export async function onRequest(context) {
  const { request, env } = context;
  const url = new URL(request.url);
  const assets = env && typeof env.ASSETS?.fetch === "function" ? env.ASSETS : null;
  // EdgeOne 的动态路由也会匹配 /foo/search，其他路径交还原站。
  if (url.pathname !== "/.well-known/search" && url.pathname !== "/.well-known/search/") {
    return assets ? assets.fetch(request) : fetch(request);
  }
  if (request.method === "OPTIONS") {
    return new Response(null, { status: 204, headers: {
      "access-control-allow-origin": "*",
      "access-control-allow-methods": "GET, HEAD, POST, OPTIONS",
      "access-control-allow-headers": "Content-Type",
    } });
  }
  if (!["GET", "HEAD", "POST", "QUERY"].includes(request.method)) {
    return new Response(null, { status: 405, headers: { allow: "GET, HEAD, POST, OPTIONS" } });
  }
  let q = url.searchParams.get("q") || "";
  let limit = parseInt(url.searchParams.get("limit") || "5", 10);
  if (!Number.isFinite(limit)) limit = 5;
  limit = Math.min(10, Math.max(1, limit));

  if (!q && (request.method === "POST" || request.method === "QUERY")) {
    // 不能只信 Content-Length，分块请求也需要限制读取量。
    const reader = request.body?.getReader();
    const decoder = new TextDecoder();
    let text = "", bytes = 0;
    while (reader) {
      const part = await reader.read();
      if (part.done) break;
      bytes += part.value.byteLength;
      if (bytes > 8192) {
        await reader.cancel();
        return md("# Query too long\n", 413);
      }
      text += decoder.decode(part.value, {stream: true});
    }
    text += decoder.decode();
    if (request.headers.get("content-type")?.includes("application/json") || text.trimStart().startsWith("{")) {
      try { q = JSON.parse(text)?.q; } catch { return md("# Invalid query\n", 400); }
    } else {
      q = text;
    }
  }
  if (typeof q !== "string") return md("# Invalid query\n", 400);
  q = (q || "").replace(/\s+/g, " ").trim().slice(0, 500);

  const indexURL = new URL("/search-index.json", url.origin).href;
  let index;
  try {
    const res = assets ? await assets.fetch(indexURL) : await fetch(indexURL);
    if (res.ok) index = await res.json();
  } catch {
    // 部分托管服务会把缺失的文件回退到 HTML 首页。
  }
  if (!Array.isArray(index?.documents)) {
    return md("# Search unavailable\n\n索引暂不可用，请稍后再试，或直接读站点根目录的 /llms.txt。\n", 503);
  }
  const docs = index.documents;
  const site = index.site || url.origin;
  const siteName = index.siteName || site;

  if (!q) {
    const endpoint = index.endpoint || `${site}/.well-known/search?q={query}`;
    const recent = docs.filter(d => d.type === "post").slice(0, 10)
      .map(d => `- [${linkText(d.title)}](${d.url})${d.date ? ` · ${d.date}` : ""}`).join("\n");
    return md(`# ${siteName} · Agent 搜索\n\n这是本站的 Agent 检索端点（形状对齐 Cloudflare Search for Agents，关键词检索）。\n\n用法：\`GET ${endpoint.replace("{query}", "<关键词或自然语言问题>")}\`，可选 \`&limit=1..10\`；也支持 POST，body 为纯文本或 JSON \`{"q":"..."}\`。返回 Markdown 原文片段与出处链接，不是 AI 生成的答案。引用请附上原文链接。\n\n站点导航：${site}/llms.txt · RSS：${site}/feed.xml\n\n## 最近文章\n\n${recent}\n`);
  }

  const tokens = tokenize(q);
  if (!tokens.length) return md(`# 搜索：${q}\n\n查询太短，换个关键词试试。\n`);

  const scored = [];
  for (const d of docs) {
    const headScore = countHits(`${d.title} ${d.description || ""} ${(d.tags || []).join(" ")} ${d.category || ""}`, tokens) * 4;
    for (const chunk of d.chunks || []) {
      const s = headScore + countHits(chunk, tokens);
      if (s > 0) scored.push({ d, chunk, s });
    }
  }
  scored.sort((a, b) => b.s - a.s);
  const max = scored.length ? scored[0].s : 1;
  // 同一文档最多 2 个片段，避免一篇文章占满结果
  const perDoc = new Map(), results = [];
  for (const r of scored) {
    const c = perDoc.get(r.d.url) || 0;
    if (c >= 2) continue;
    perDoc.set(r.d.url, c + 1);
    results.push(r);
    if (results.length >= limit) break;
  }

  if (!results.length) {
    return md(`# 搜索：${q}\n\n没有找到相关内容。可以换个关键词，或读站点导航 ${site}/llms.txt 后直接抓原文。\n`);
  }

  const body = results.map((r, i) => {
    const rel = (r.s / max).toFixed(2);
    const meta = [r.d.date, r.d.category, (r.d.tags || []).join(" / ")].filter(Boolean).join(" · ");
    return `## ${i + 1}. [${linkText(r.d.title)}](${r.d.url})\n\n${meta ? `_${meta} · relevance ${rel}_\n\n` : `_relevance ${rel}_\n\n`}${r.chunk.trim()}\n`;
  }).join("\n---\n\n");

  return md(`# 搜索：${q}\n\n共 ${results.length} 条相关片段（关键词检索，原文摘录）。引用请附上原文链接。\n\n${body}`);
}
