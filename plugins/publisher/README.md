# 文章发布助手

独立的纯 Go/WASM 插件，提供公众号主题排版与草稿保存、小红书分页卡片导出。无需 Node 服务，渲染和图片生成在本地完成；下载文章里的远程图片及保存公众号草稿时会访问网络。

## 宿主要求

必须使用 [expoli/ArcMD 的发布插件分支](https://github.com/expoli/ArcMD/tree/feat/publish-plugin-host)，它基于 0.8.4 并加入 `preview`、`clipboard`、`files` 响应协议及 `clipboard:write` 权限。普通官方 0.8.4 缺少这些接口，不能只安装插件 ZIP。当前宿主不强制校验清单的 `engine` 字段，请以此兼容性说明为准。

## 社区目录安装与更新

这是 [expoli/arcmd-plugins](https://github.com/expoli/arcmd-plugins) 维护的社区插件。配套宿主中可保存自己的插件目录，随后从「资料库 → 插件」安装或使用 CLI：

```sh
arcmd plugin:registry url=https://github.com/expoli/arcmd-plugins/releases/download/catalog/index.json
arcmd plugin:install source=dev.arcmd.publisher
arcmd plugin:update check
arcmd plugin:update id=dev.arcmd.publisher
```

也可从仓库的 Releases 下载 ZIP 本地安装。后续更新按当前目录中的插件 ID 检查；配置、凭据和草稿关联不在安装目录中，更新插件会保留它们。设置中的自动更新只处理无新增权限的版本；新增权限仍需确认。

## 使用

1. 在「资料库 → 插件 → 从本地安装」选择生成的 ZIP。
2. 打开文章，执行「发布助手：公众号预览」。
3. 选择纸上杂志、极简蓝或暖色手记主题，调整主题色、字号、行距、标题、作者、摘要、封面和 CSS，点击「刷新预览」。主题色留空时跟随主题默认色。刷新成功后，样式会作为下次打开的默认值；文章标题、作者、摘要和封面不会跨文章记忆。
4. 使用宿主的「复制富文本」或「导出 HTML」，也可以点击「保存公众号草稿」。
5. 小红书入口提供实际 PNG 分页预览。确认后导出图片 ZIP 和文案，在创作者后台上传。它不会自动登录或发布小红书。

公众号设置中的 AppID、AppSecret 使用宿主的凭据存储，不写进文章。接口调用需要账号具有相应权限，并将出口 IP 加入公众号白名单。只创建或更新草稿，不调用正式发表或群发接口。

## 主题和图片

- 自定义 CSS 使用 `selector { property: value; }` 格式，例如：

```css
h2 { color: #b91c1c; border-bottom: 2px solid #b91c1c; }
p { line-height: 1.9; }
```

- 支持静态选择器以及颜色、字体、间距、边框等白名单属性。规则按输入顺序应用并内联；不支持 `@media`、`@import`、CSS 变量、伪元素、外部资源和 `!important`。预览遇到不支持的 CSS 会显示错误。
- 可读取文档相对路径、空间根目录路径、中文路径、Markdown 图片、HTML `img` 与 `![[图片.png|宽度]]`。HTTPS 图片由宿主取回后嵌入预览；HTTP 仍受宿主的网络策略限制。
- 文内图片支持 PNG/JPEG/GIF。公众号正文上传时，GIF 会转换为首帧 PNG，动画不保留。SVG、WebP 等需先转换为 PNG/JPEG。
- `gradient:...` 编辑器封面会回退为正文第一张图片。没有封面仍可预览、复制和导出，保存公众号草稿前需要提供真实图片。
- 内部 frontmatter 和隐藏注释不进入成稿。代码中的注释保留。

## 小红书卡片

输出 1080×1440 PNG，首张为封面，正文按实际字形宽度换行。短段落尽量整段分页，超长段落才跨页。小红书预览只显示确实影响卡片的字段；公众号自定义 CSS、字号和行距不用于 PNG 卡片。

表格转换为保留各行各列的文本，代码自动折行；公式和 Mermaid 以源文本保留，未承诺原生公式/图表渲染。部分表情和罕见扩展字符可能缺少字形。单次最多 100 页；插件输出同时受宿主 16 MiB 单项、32 MiB 总量限制，过大的文章会提示拆分。

字体内嵌 Noto CJK 字体集合，使用简体中文字体；来源为 [Noto CJK](https://github.com/notofonts/noto-cjk)，许可及版权见随包附带的 `FONT-LICENSE.txt`。

## 草稿关联与不确定结果

草稿按公众号 AppID、空间 ID、文档路径关联。第一次保存新增草稿，再次保存更新关联草稿；文档改名或换空间后会使用新的关联。

保存前会记录提交意图。网络断开且无法确定微信是否接受请求时，会阻止重复新增，提示到公众号后台核实。请不要盲目删除状态或反复提交。此版本尚未提供草稿关联修复界面；如遇此情况，核实后台结果后再由维护者修复该文档的插件状态。

## 构建与验证

```sh
go test ./plugins/publisher
go run ./scripts/build_catalog.go -out dist
```

安装包为 `dist/dev.arcmd.publisher-0.1.1.zip`。本插件使用新宿主协议，配套修改需同时部署。测试使用模拟 HTTP 和本地图片，不需要真实凭据，也不会外发文章。真实公众号账号权限和后台排版仍需使用者在自己的账号下验证。
