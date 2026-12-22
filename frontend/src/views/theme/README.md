# 主题列表配置

在主题 `config.json` 的 `customConfig` 中添加一个 `type: "array"` 配置项。每个列表保存为对象数组。客户端根据 `arrayItems` 渲染每一行，主题模板自行决定如何展示这些数据。

## 示例

以下为一份可以直接加入 `customConfig` 数组的阅读清单。将分组、名称与字段名换成主题自己的命名即可。

```json
{
  "type": "array",
  "group": "阅读",
  "name": "readingList",
  "label": "推荐阅读",
  "note": "每条推荐可选择一篇文章，也可以直接填写网址。",
  "value": [],
  "arrayItems": [
    { "type": "input", "name": "caption", "label": "推荐语", "value": "" },
    { "type": "input", "name": "url", "label": "文章", "card": "post", "value": "" },
    { "type": "toggle", "name": "visible", "label": "显示", "value": true }
  ]
}
```

填写一行后，`readingList` 的值可能如下。行号和编辑器状态不会写入配置。

```json
[
  { "caption": "从日记开始写作", "url": "https://example.org/post/journal/", "visible": true }
]
```

使用 Gridea Pro 的 Jinja2 模板时可这样读取。

```html
{% for row in theme_config.readingList %}
  {% if row.visible and row.caption %}
    {% if row.url %}
      <a href="{{ row.url }}">{{ row.caption }}</a>
    {% else %}
      <span>{{ row.caption }}</span>
    {% endif %}
  {% endif %}
{% endfor %}
```

## 字段约定

- 列表的 `name` 在主题内唯一，每个子字段的 `name` 在同一行内唯一。使用稳定的字段名，修改界面文字时只改 `label` 或 `note`。
- 列表的 `value` 是初始行。每个子字段的 `value` 是新行的默认值。行按数组顺序排列，删除至空会保留空数组。编辑一行不会删除这一行未声明的旧字段。
- 只需短句时可只声明一个 `input` 字段。列表仍保存对象数组，模板可用 `row.caption` 读取。
- 顶部「添加项目」追加一行，每行的加号在当前行之后插入。修改后在自定义配置中保存，站点发布流程不变。

| 子字段声明 | 操作 | 保存值 |
| --- | --- | --- |
| `input` | 编辑单行文字或网址 | 字符串 |
| `input` 配合 `card: "post"` | 搜索已发布文章、手填或清空网址 | 网址字符串 |
| `textarea` | 编辑多行说明 | 字符串 |
| `select` 或 `radio` | 从 `options` 中选择，每项提供 `label` 和 `value` | 所选值，保留数字、布尔或字符串类型 |
| `switch` 或 `toggle` | 开关 | 布尔值 |
| `picture-upload`、`picture` 或 `image` | 上传、输入图片地址或重置为默认值 | 路径或网址字符串 |

选择文章后，控件显示已发布文章的标题，配置中仍只保存网址。点击标题可换选、清除或在弹层底部输入网址并按回车。本站相对路径、带或不带尾斜线的文章网址都能匹配。无法匹配的旧链接和外站网址保留原值。

文章选择器按当前站点的域名和文章路径生成网址。已保存的网址不会在文章改名或站点迁移后自动更新。兼容旧版客户端时，可先用普通 `input` 存网址，更新客户端后再给原字段加 `card: "post"`，无需改名或迁移数据。

## 开发验证

在 frontend 目录执行 `./node_modules/.bin/tsx scripts/theme-array.mts`。回归界面时分别检查标题列表、带文章选择器的多字段列表和含图片与多行说明的相册。验证增删后编辑仍指向正确行，切换分组不丢内容，保存失败不会修改站点状态，清空后可重新添加。
