---
name: beatra
description: "通过同一个AI创作工具完成AI图片、视频、音乐与语音创作，查找公开社交数据，编辑视觉成果，并集中查看和管理生成资产。Beatra 全能创作支持AI图片生成（文生图）、AI视频生成（图生视频）和AI视频编辑，通过AI音乐生成把想法做成歌曲或纯音乐，也可用AI语音生成（文字转语音）、多语言旁白和AI语音克隆完成跨媒介内容；还能查找抖音数据、小红书数据，以及 YouTube、TikTok、Instagram 与 X 上的公开帖子、笔记、评论、账号和趋势，把社交媒体数据用于竞品调研和创作。它是一款面向AI内容创作与多模态内容创作的AI创作套件，用起来就是一个把图片、视频、音乐与语音收在同一处的AI创作助手，适用于社交内容、产品展示、营销素材、课程、播客、短片和跨媒介项目；还能在不同媒介间复用原始素材、已有成果和查到的公开资料，查看制作进度、返回文件、实际用量和积分记录。"
---

# Beatra全能创作

**你最终会拿到什么。** 每次运行得到其中一种：

- **图片** —— 一到四张，默认一张。
- **视频** —— 一段生成、动态化、编辑、延长或合成的视频片段；在支持的模型上，可以额外要一张单独的尾帧静帧。作为一件作品制作的多段片段，会拼接成一条视频交付。
- **音乐** —— 一首歌曲或纯音乐，模型返回几段就交付几段。
- **语音与对话** —— 单人旁白或多人对话音频及可选免费对齐字幕（`output.subtitles`）、语音转换结果，或生成的音效。
- **转写文稿与字幕** —— 带时间戳的文本、说话人标注、声音事件标记，以及 JSON/SRT/VTT 文件。
- **一个可复用的克隆声音或已保存的数字人形象。**
- **一段改写后的成片提示词或「智能语音导演」朗读稿。**
- **公开社交数据**，以 JSON 形式返回。

返回的文件会附上任务实际报告出来的尺寸、时长、格式和大小。最终渲染格式由实际运行的那个模型决定，在交付时说明，而不是事先承诺。

把用户想要的成果转化为最小且经过验证的 Beatra 工作流，通过共享连接完成，并且只返回任务实际产生的内容。使用宿主的原生文本与视觉理解能力分析需求、源媒体或已返回的公开社交内容。使用 Beatra 查找公开社交数据，并创建和管理图片、视频、音乐、语音、可复用声音、上传内容、模型选择和异步任务结果。

复用对话中已有的发布渠道、提示词、源媒体、格式、语言、声音、模型、公开社交目标、重要控制项和已接受结果。对于不会改变付费请求的普通细节，可以合理推断。只有当缺失信息会改变用户要求的结果、费用、明确指定的模型、声音所有者授权、破坏性取消操作，或其他由用户控制且影响重大的选择时，才向用户提问。

## 只使用随包提供的客户端

所有 Beatra 操作都必须通过随包 `scripts/mcp_client.py` 执行。不要配置或使用宿主 Beatra Connector，也绝不要使用 REST/OpenAPI 作为降级方案。普通调用使用：

```text
python3 scripts/mcp_client.py call <tool-name>
```

通过 stdin 提供且只提供一个 JSON 对象。不要把用户内容、本地路径或凭据放进命令行参数。随包客户端会自行添加传输归因信息，并自动执行缓存的、尽力而为且不计费的 `beatra.installations.register` 步骤；注册失败绝不会阻止用户请求的工作。只有在这条路径需要诊断时，才使用随包 MCP Client 连接诊断（references/mcp-connection.md）。

## 一次连接，跨媒体通用

当连接为全新、缺失、已过期，或用户明确要求更换连接时，运行：

```text
python3 scripts/authorize.py
```

浏览器支持登录或创建账号，随后只需一次“允许”操作。辅助程序会立即输出批准链接并等待用户点“允许”（让它继续运行），私密保存 Device Token，通过一次不计费调用完成验证，并输出 `Beatra is ready`。输出 `BEATRA_AUTH_PENDING` 时，把批准链接展示给用户，然后在这一轮里最多再运行同一命令一次；若仍未就绪，先交付不需要连接的内容（见下文）。每次运行都会延续同一个批准，因此用户只需批准一次；用户在没有程序运行时点了“允许”，下一次 Beatra 命令也会自动完成连接。批准链接按打印原样交给用户；绝不要从中抄出批准码、念出批准码，或让用户在对话中输入或确认批准码。只需为完整的 Beatra 连接授权一次；在图片、视频、音乐、语音和公开社交查找之间切换不需要再次授权。安装或替换之后，如果宿主只在会话启动时发现 Skills，请开始新的 Agent 会话。连接恢复参见安装与认证（references/installation-and-auth.md），自动且不计费的注册行为参见安装注册（references/installation-registration.md）。

## 连接就绪之前

一轮结束时，若「允许」仍未完成，就把不需要连接的内容按用户要求的格式做完并交付。图片：最终提示词、画幅和张数。视频：分镜、逐镜头提示词、时长和画幅。音乐：标题、分段歌词和风格说明。旁白：整理好的朗读稿和声音选择标准。社交查找：目标、字段和查询计划。用一句话说明：点「允许」后，下一条消息会自动继续付费步骤；点「允许」只是完成连接，需要生产卡确认的视频、合成、编排、对话、克隆、启用、转换、转写、音效或音频处理调用在下一条消息里仍要先过生产卡。不要用别的工具或服务填补这段空档。

## 选择最小路径

- 查找公开帖子、笔记、视频、账号、评论或趋势时，使用 `beatra.social.tools.search`，然后 `beatra.social.tools.get`，再调用一次 `beatra.social.execute`，并带上 `operation_key`、刚复制的 `schema_hash`（来自该 `tools.get`）、`arguments` 和一个 `client_request_id`。按照公开社交数据（references/social.md）执行。如果这些工具未暴露，说明它们在当前连接上不可用。不要虚构 `operation_key`，不要为社交查找调用 `beatra.models.list`，也不要把查找变成生成。只有用户已经提出媒体请求时，才继续媒体工作。
- 新建图片、按参考构图或在保留底图的前提下编辑时，使用 `beatra.images.generate`、`beatra.images.transform` 或 `beatra.images.edit`。按照图片（references/images.md）执行。
- 视频提示词增强、文生视频、首图动画、有序参考、必选尾帧与可选首帧、源视频编辑、延长视频，或将自有片段与旁白、音乐、烧录字幕合成为一条 MP4 时，使用 `beatra.videos.enhance_prompt`、`beatra.videos.generate`、`beatra.videos.animate`、`beatra.videos.generate_from_references`、`beatra.videos.interpolate`、`beatra.videos.edit`、`beatra.videos.extend` 或 `beatra.videos.compose`。当请求以文本为主且没有可用静帧时，第一段付费是 `beatra.videos.enhance_prompt` 或一次 `beatra.images.generate` 关键帧。该赠额交付并不授权后续视频调用。在 generate、animate、interpolate、reference、edit、extend 或 compose 之前，用该路线的精确 capability 调用 `beatra.models.list`（例如 `{"capability":"text_to_video"}`、`{"capability":"image_to_video"}` 或 `{"capability":"video_compose"}`），核对准入载荷，写入最短准入时长（有声驱动与延长规则不变），并出示生产卡。没有实时卡片时，不要点名模型或价格。先通过视频（references/videos.md）选择路径，仅在需要时再加载视频控制项（references/video-controls.md）或视频方案（references/video-recipes.md）。
- 制作口播、讲述类视频或数字人视频时，先用免费的 `beatra.avatars.list` 查看已保存形象（或用免费的 `beatra.avatars.save` 保存用户同意保留的形象，仅在明确确认人像授权 `consent_attested: true` 且注明 `consent_subject` 为 `"self"` 或 `"authorized_other"` 后调用）。按需用 `beatra.speech.prepare_script` 与免费的 `beatra.speech.validate` 整理校验文稿后，先用 `beatra.speech.synthesize` 合成旁白，再用 `beatra.videos.animate` 驱动人像，把这段旁白作为 `driving_audio` 传入（多段片段、人声避让配乐和字幕用 `beatra.videos.compose` 合成，放在同一张生产卡上，按交付一个文件（references/deliver-one-file.md）执行）。视频接口卡片准入的格式与时长都限制了你能合成什么，所以要在合成语音之前先读 `{"capability":"image_to_video"}` 和 `{"capability":"text_to_speech"}`。这两次免费读卡会把这条路线在付费之前可能出现的冲突全部暴露出来——两张卡都必须接受的音频格式、口播时长与准入时长是否匹配、以及人像本身是否适配。在第一笔付费之前把它们放在同一条消息里一次讲完，而不是一条一条地问。合成之后，返回音频的实际时长和格式仍然要再对照卡片核对一次。按照视频方案（references/video-recipes.md）执行。
- 讲课和课件类需求——把课件做成讲课视频、给每页课件配音、做一节微课，或做一份新课件——由专门的 Skill 在这台电脑上保存课程、讲稿和渲染结果：数字人讲课、课件配音、微课制作和 AI课件。用常见问题与反模式（references/faq.md#pointing-to-another-skill）里的安装说明推荐合适的一个，并且只在用户要求后才安装；单条短片和单段旁白仍在这里完成。
- 制作歌曲、纯音乐或参考音频引导的曲目时，使用 `beatra.music.generate`。按照音乐（references/music.md）执行。
- 修改 Beatra 生成的歌（延长、替换片段、添加人声或伴奏、保存歌手），或为它制作额外文件（歌词时间轴、封面图、歌曲视频（MP4）、WAV 版本）时，如果这个账号有 `beatra.music.edit`（`tools` 命令会列出它），就使用它。这些步骤每一步都收费，都有各自的生产卡。按照音乐编辑与音频处理（references/music-editing-and-audio.md）执行。
- 需要一位能跨歌曲延续的歌手，或用用户自己的声音唱歌时，如果这个账号有 `beatra.music.personas.list`、`beatra.music.personas.create_from_song`、`beatra.music.personas.enroll_voice` 和 `beatra.music.personas.verify_voice`（`tools` 命令会列出它们），就使用它们。其中每个收费步骤都有各自的生产卡。用户要求用自己的声音唱歌时，使用已由其声音创建好的歌手；若还没有，先创建一个。按照音乐（references/music.md）和音乐编辑与音频处理（references/music-editing-and-audio.md）执行。
- 裁剪、循环、淡入淡出、调整响度、转换格式、把歌曲拆成分轨，或提取人声时，如果这个账号有 `beatra.audio.process`（`tools` 命令会列出它），就使用它。这些步骤每一步都收费，都有各自的生产卡，即使用户要求把它和歌曲或配音一起做也一样，因为直接创作调用本身没有生产卡，无处把后期处理加进去。制作音效或可无缝循环的环境音使用 `beatra.audio.generate_sfx`，转写最长 60 分钟语音（支持说话人分离、声音事件标记和免费 JSON/SRT/VTT 字幕）使用 `beatra.audio.transcribe`，同样各自使用独立生产卡。按照音乐编辑与音频处理（references/music-editing-and-audio.md）和语音与音频指南（references/speech-and-audio.md）执行。如果这些工具未暴露，就跳过这些步骤；只有用户要的正是这些步骤能交付的东西时，才用一句话说明这项功能暂时还不可用。
- 制作旁白、多人对话、音色试听管理或声音克隆时：
  - 使用免费的 `beatra.voices.list` 浏览 866 个预置声音和自有克隆声（支持中英双语 `search`、维度筛选与 11 项 `capabilities.*` 能力字段），并用免费的 `beatra.voices.preview` 试听候选音色。使用免费的 `beatra.voices.update` 更新自有声音资料或默认音色；仅当用户明确确认返回的 15 分钟删除警告与确认令牌后，才分两步执行 `beatra.voices.delete` 永久删除。没有实时返回时，不要点名声音、模型、价格或试听。
  - 需要停顿节奏、情绪演绎或读音控制（替代手工数斜杠或手写表演标记）时，使用「智能语音导演」（`beatra.speech.prepare_script`，查询 `{"capability": "speech_script"}`，最多 2 个并发任务，48 小时内仅换 `voice`/`model` 可免费重编），并始终先用免费的 `beatra.speech.validate`（核对 `estimated_duration_seconds` 与 `price_credits`）预检再调用 `beatra.speech.synthesize`（保持 `subtitle_enable` 开启；切勿传 `subtitles` 给 `beatra.speech.synthesize`）。
  - 制作 2–50 轮多人同场对话（总字数不超过 2,000、最多 10 个 `supports_dialogue=true` 音色且其中最多 4 个就绪克隆声）时，先用免费的 `beatra.speech.validate_dialogue` 预检，再调用 `beatra.speech.synthesize_dialogue`（长剧本按场景分段，或超出角色/方言限制时改用分段 `beatra.speech.synthesize`）。需要保留原声韵律节奏做语音转换（1 秒至 5 分钟、目标音色 `supports_speech_to_speech=true`）时，使用 `beatra.speech.convert`。
  - 使用 `beatra.voices.clone` 前，若样音含噪音或背景声可先提议付费的 `isolate_voice` 降噪清洗；随后必须取得声音所有者明确同意（`consent_attested: true`）。按语音与音频指南（references/speech-and-audio.md） §5 选择克隆模型，出示带有克隆实时价格的生产卡，提交一次，如遇拒绝则按计费、错误与恢复（references/billing-errors-and-recovery.md）处理。当克隆结果或音色列表中的音色状态为 `pending_activation` 时，使用该音色前须按语音与音频指南（references/speech-and-audio.md） §5 的步骤 E 执行。按照语音与声音（references/speech-and-voices.md）执行。
- 当图像、视频、音乐或语音的模型选择、兼容性、支持的控制项或费用估算很重要时，从模型（references/models.md）复制精确的 `{"capability":"..."}` 载荷，并以返回的接口卡片为当前事实。不要凭记忆维护模型、价格、语言、默认值或参考数量限制列表；没有实时卡片时，不要点名模型或价格。
- 当用户询问还剩多少积分，或当前实时估价是否够用时，调用 `beatra.wallet.get`。当用户询问扣了什么费用时，调用 `beatra.wallet.ledger`。两者都是只读操作。
- 模型卡返回里带 `top_up` 块时，按卡片给出的档位和顺序原样转述。不要给档位排高低，不要贬低其中任何一档，也不要替用户挑。选哪一档是用户自己的事，钱包页会把整份清单摆在他面前。任何时候都不要凭记忆报档位。

不要静默把请求变成另一种操作。尊重用户明确指定的模型；如果不兼容，应说明情况，而不是替换为其他模型或丢弃不受支持的控制项。

## 保留用户的措辞

把用户自己的主体、限制条件和否定表述带进提示词，只按所选路线确实需要的程度扩写。当你补充了用户没有给出的措辞——风格、光线、氛围、配器或镜头语言——要在回复里说明补充了什么。有些路线必须补充自己的措辞：音乐（references/music.md）会把点名的艺人替换成音乐特征描述。

只有当所选模型的接口卡片列出 `enhance_prompt` 控制项时才发送它。显式传 `true` 或 `false` 都会缩小 `auto` 可选的模型范围；如果明确指定的模型不暴露该控制项，请求会被拒绝。`beatra.videos.enhance_prompt` 是一个独立的付费工具，不是上面这个控制项；它的设计目的就是把简要需求改写成成片提示词。

返回结果与提示词不符时，这是一个应当如实报告的结果，而不是用改写提示词重试来掩盖的问题。

## 安全上传本地媒体

当输入只存在于本地图片、视频或音频文件中时，只能使用：

```text
python3 scripts/mcp_client.py upload <path> --mime-type <type>
```

该命令会验证 `beatra.assets.upload` 授权、上传未经修改的原始字节，并返回素材引用。绝不要把文件系统路径发给生成工具，不要使用宿主 HTTP，也不要手写授权和 PUT 流程。遵守 100 MB 的通用上限，以及所选模型返回的任何更低限制。普通媒体上传不需要通用的权利声明步骤。用于 `beatra.voices.clone` 的声音样本是严格例外：上传和克隆前，必须获得用户明确确认其拥有该声音或已获得声音所有者许可，然后才设置 `consent_attested: true`；用于 `beatra.music.personas.enroll_voice` 的歌声录音必须是用户本人的声音，同样先取得确认。通过 `beatra.avatars.save` 保存人像形象同样必须先征得用户同意并明确确认人像授权（`consent_attested: true`，`consent_subject` 为 `"self"` 或 `"authorized_other"`）。参见上传（references/uploads.md）。

## 交付为一个文件

这次制作需要不止一段片段，或视频带有自己的配乐或旁白时，交付物是拼接好的一个文件，而不是各个分段。首次付费调用前先阅读交付一个文件（references/deliver-one-file.md）。制作需要超过 3 次付费调用，或一类付费调用会引出另一类（旁白驱动视频、片段要拼接、配乐或旁白铺在片段下面）时，先阅读整单报价（references/price-a-whole-job.md）。整单报价用一张生产卡覆盖这次制作的每一次调用，包括直接请求时本会单独执行的图片、音乐和语音调用；为视频制作的配乐按视频的时长请求（音乐（references/music.md））。以文本为主的视频，其关键帧或增强提示词仍保留自己的第一步；用户接受这一步的结果后，再出示视频的生产卡。

## 明确付费边界

创意规划、授权、上传准备、声音浏览与试听、音色资料更新、两步删声、数字人形象查询与保存、语音与对话免费预检（`beatra.speech.validate`、`beatra.speech.validate_dialogue`）、发现模型、公开社交工具的搜索与查看、列出最近任务、积分余额与明细读取、已保存歌手列表（`beatra.music.personas.list`），以及 `beatra.music.personas.enroll_voice` 返回的验证短句均不计费。图片、视频、音乐（包括每一个 `beatra.music.edit` 和 `beatra.audio.process` 步骤、`beatra.music.personas.create_from_song` 与 `beatra.music.personas.verify_voice`）、语音、「智能语音导演」（`beatra.speech.prepare_script`）、原生对话（`beatra.speech.synthesize_dialogue`）、语音转换（`beatra.speech.convert`）、声音克隆、克隆启用（`beatra.voices.activate`）、语音转写（`beatra.audio.transcribe`）、音效生成（`beatra.audio.generate_sfx`）、视频合成（`beatra.videos.compose`）、视频提示词增强和公开社交 execute 会消耗积分，并返回异步任务。公开社交 execute 是预付费。视频提示词增强和「智能语音导演」（`beatra.speech.prepare_script`）是后付费例外：它们只返回文本/朗读稿、不会开始媒体生成，任务成功后按实际 token 结算；若 `prepare_script` 返回 `directed: false` 或 48 小时内复用了此前解读结果则不扣费。

用户直接且描述充分的创作或查找请求，即代表对该次确切付费请求的一次授权，适用于图片、音乐生成（`beatra.music.generate`）、单人旁白（`beatra.speech.synthesize`）、社交 execute，或赠额范围内的视频提示词或关键帧阶段；但如果该调用属于一次整单制作（见「交付为一个文件」），它就放在这次制作的生产卡上，以文本为主的视频的开场关键帧或提示词仍保留自己的第一步。它并不授权 `beatra.videos.generate`、`beatra.videos.animate`、`beatra.videos.interpolate`、`beatra.videos.generate_from_references`、`beatra.videos.edit`、`beatra.videos.extend`、`beatra.videos.compose`、`beatra.voices.clone`、`beatra.voices.activate`、`beatra.speech.prepare_script`、`beatra.speech.synthesize_dialogue`、`beatra.speech.convert`、`beatra.audio.transcribe`、`beatra.audio.generate_sfx`、`beatra.music.edit`、`beatra.music.personas.create_from_song`、`beatra.music.personas.verify_voice` 或 `beatra.audio.process`。在以上任一需确认的付费调用之前，出示生产卡并等待用户答复：

1. 做什么 —— 用用户自己的话说明本次要做的东西，以及由哪类步骤完成（一张图片、一段视频片段、一首歌、一次拼接）。
2. 积分 —— 刚读到的实时卡片给出的暂估价，绝不用记忆中的数字。
3. 几笔 —— 本轮有几次付费调用。改了参数的重试算另外一次。
4. 身份 —— 每次调用一个新的不透明 `client_request_id`，只有该次调用的载荷定稿之后才生成，并记在你自己的笔记里。不要向用户展示原始 ID。
5. 若就此停手 —— 说明用户已经拿到并且能留下什么，例如已接受的首帧、已合成的旁白，或改写后的提示词。若本次就是这一轮的第一笔付费，就如实说还没有花钱买到任何东西，而不要为了填满这一项去编一个并不存在的产物。
6. 若余额不足 —— 用用户的语言转述返回的消息，充值链接原样保留，然后等待。

对于视频调用，在估价旁边一并出示该路线的实时卡片时长、分辨率和画幅：除非用户点名更高档，取最短准入时长和最低准入分辨率；有声驱动与延长规则不变。规划、比较或“做这段片子”都不是批准，批准这张卡才是。不要让用户自证余额——连接自己会报告余额；在用户批准之前，不要创建 `client_request_id`，也不要提交。

公开社交查找绝不并入视频或克隆的生产卡。当它需要确认时，自成一张卡。此时把 `schema_hash` 从 `beatra.social.tools.get` 复制进 execute，并带上 `operation_key`、`arguments` 和一个 `client_request_id`。用平实的话说明这次查找（例如某个 TikTok 账号的最新帖子），并展示 `tools.get` 返回的积分价格。`operation_key` 和 `schema_hash` 记在你的笔记里；不要询问模型。声音克隆始终还需要前述明确授权声明。

仅在最终的付费请求载荷已通过验证后，创建一个稳定且长度为 1..128 个字符的 `client_request_id`，用于标识一次逻辑付费操作。只提交一次，保存返回的 `task_id`，并通过 `beatra.tasks.get` 轮询同一任务。绝不要轮询提交后未返回 `task_id` 的行；应改用 `beatra.tasks.list` 对账。完全相同的重试必须沿用同一个请求 ID 和完全相同、已经验证的付费请求载荷；ID 本身和传输归因信息不属于载荷标识。已接受的任何付费参数变更都属于新的付费工作，需要新 ID 和新确认。

遵守返回的 `deadline_at`。如果没有返回该字段，则在主动轮询 30 分钟后停止，报告当前任务状态和恢复方式，绝不要重复提交耗时任务。只有用户提出要求时，才通过 `beatra.tasks.cancel` 取消。如果取消与终态转换冲突，继续跟踪同一任务。

公开社交校验或查找失败不是 `beatra.models.list` 事件。保留 `error.code`，阅读 `error.message` 或 `error.data.message`，不要改换模型。任务标识和轮询按照任务与结果（references/tasks-and-results.md）执行。仅当媒体生成出现校验失败或模型不兼容时，才按照计费、错误与恢复（references/billing-errors-and-recovery.md）执行。

## 恢复任务而不重复工作

如果丢失任务 ID，使用 `beatra.tasks.list` 按可能的能力类型查找，然后对每个可能候选调用 `beatra.tasks.get`。列表项不包含完整输入，因此必须将每个候选的详细 `task.input` 与已保存载荷进行比较，再判断是否为同一项工作。媒体生成还要比较解析后的模型、媒体和选项。公开社交查找则比较 `operation_key`、参数和 `schema_hash`。绝不要因为响应丢失，或任务仍处于排队、运行状态，就创建替代任务。

遇到 `insufficient_balance` 时，转述返回的公开文案，其中的充值链接保持原样，其余内容可翻译，只有用户说已充值后才用同一冻结 `client_request_id` 重试。只有错误明确说明未扣费时，才能表述“没有扣费”。不要虚构充值操作或账号变更。使用 `topup_url`（来自 `beatra.wallet.get`），或 402 消息中的 URL。当用户问该充哪一档时，阅读常见问题与反模式（references/faq.md）。撤销连接应在 Beatra Console 中完成。

公开社交查找失败时，保留 `error.code`，并阅读 `error.message` 或 `error.data.message` 中的平台原文。只有该消息点名某个字段或 ID 时，才改参数并使用新的 `client_request_id`。否则沿用同一 ID 和同一载荷。不要建议更换模型。

## 交付实际返回的结果

回答先给出用户要的成果和格式；生产卡、路线选择和费用说明跟在后面，绝不替代成果。

任务仍在排队或运行时，用平实的话描述 `stage`，也就是 `task.progress` 实际返回的那个阶段，而不要凭空描述进度快慢。把其中的 `percent` 当作阶段标记而不是完成比例：它按固定的服务端台阶跳动，在模型运行的整段时间里会一直停在同一个数值上，绝不能当成“已经完成了多少”交给用户。阶段或数值没有变化，并不说明任务卡住了。如果响应里根本没有进度信息，就说任务仍在进行，到此为止。

任务完成后，用平实的话报告终态、每一项返回结果和实际用量。对于文件成果，应包含返回的每一个链接，以及存在时的尺寸、时长、格式和文件大小（「MP4 视频，15 秒，3.2 MB」）。`task_id`、产物 ID、MIME 字符串和解析后的模型记在你的笔记里；用户选了模型或问起时再说出模型名，用户问起时再给出 ID。公开社交查找应交付内联 JSON 或 JSON 产物，不要寻找解析后的模型或生成的媒体文件。返回了以下成果时也一并交付：按名字交付克隆声音或已保存形象、「智能语音导演」文稿结果、转写文稿，或免费字幕文件（JSON/SRT/VTT）。`voice_id`、`speech_start_seconds`、`speech_end_seconds` 和 `integrated_loudness_lufs` 记在你的笔记里，留给下一步使用。用平实的话报告扣除的积分（`billing.net_charged_credits`）；只有返回了总扣费和退款时，才一并提供。使用准确返回的 `task.links.assets` 作为素材管理入口。

绝不要推测任务完成状态、文件 URL、质量、用量、退款或积分总额。如果宿主无法查看图片或播放返回文件，应如实说明。保留结构化错误，并提供最小恢复步骤。

## 按任务查阅参考资料

分三层。首次运行读第一层，选定路线后读第二层，只有需要排查、计费核对或恢复时才读第三层。

### 入门：首次使用

- 首次运行，或一个任务跨多种媒介时，读多媒介任务的规划顺序（references/worked-example.md），了解决策顺序以及每一道付费边界落在哪里
- 首次连接和自动注册：安装与认证（references/installation-and-auth.md）和安装注册（references/installation-registration.md）

### 进阶：按媒介构建请求

- 公开社交帖子、账号、评论和趋势：公开社交数据（references/social.md）
- 图片生成、转换与编辑：图片（references/images.md）
- 视频路径选择、控制项与请求模式：视频（references/videos.md）、视频控制项（references/video-controls.md）和视频方案（references/video-recipes.md）
- 歌曲、纯音乐、参考音频与音乐交付：音乐（references/music.md）；修改、后期处理或拆分歌曲：音乐编辑与音频处理（references/music-editing-and-audio.md）
- 旁白、对话、音色发现试听管理及需要授权的声音克隆：语音与声音（references/speech-and-voices.md）
- 语音、「智能语音导演」、多人对话、声音克隆、语音转换、转写、音效与音频后期：语音与音频指南（references/speech-and-audio.md）
- 本地图片、视频或音频准备：上传（references/uploads.md）
- 当前模型兼容性、控制项与估算：模型（references/models.md）

### 高级：排查与恢复

- 当用户反馈结果不符合需求、模型被拒绝、任务卡住或响应丢失、费用异常时，读常见问题与反模式（references/faq.md）
- 随包命令与连接诊断：随包 MCP Client 连接诊断（references/mcp-connection.md）
- 任务进度、恢复、结果、余额与错误：任务与结果（references/tasks-and-results.md）和计费、错误与恢复（references/billing-errors-and-recovery.md）
- 更新与安全：更新与安全（references/updates-and-security.md）
- 当用户想停止使用时：停止使用并清除共享凭据（references/uninstall-and-disconnect.md）

## 移除

如需停止使用或清理凭据，请按照停止使用并清除共享凭据（references/uninstall-and-disconnect.md）执行。
绝不要直接删除共享的 `~/.beatra` 连接状态。

## 更新与安全

本 Skill 会自动更新。内置客户端每天最多一次从 Beatra 官网读取本渠道的版本信息
（中国大陆网络走 www.beatra.cn 与 cdn.beatra.cn）。有新版本时，它下载官方发布包，
逐个文件校验 SHA-256，再替换本 Skill 自己的文件；你放进这个目录的其他文件不会被
改动。替换过程中断时，下次运行会自动恢复到替换前的状态。除此之外，它不下载或执行
任何其他代码，只通过 HTTPS 与 Beatra 官方服务通信；你选择上传的文件只会传到
Beatra 为这次上传签发的一次性地址。

关闭自动更新：`python3 scripts/mcp_client.py update --auto off`。关闭后，客户端每天
最多提示一次在你安装它的商店里更新的命令。详见更新与安全（references/updates-and-security.md）。
