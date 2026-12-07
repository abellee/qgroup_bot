# QQ 群机器人

入群审批、群聊模型回复和管理后台沿用现有配置，见 `config.example.env`。

## 入群申请

精确匹配后台邮箱或用户名后，`chat_group_left_at`（退群时间）不为空的一律保持待审，交给人工。其余用户优先查询已完成的余额充值订单，有已支付完成的充值记录就通过活动检查，无需再检查访问记录；未充值的继续按原有非公告活动规则判断。禁用账号、成员邀请、查无账号等原有人工处理规则保留。支付订单接口不可用时，仍可按已有活动记录放行，没有足够证据则留待人工处理。

后台用户列表必须返回 `chat_group_left_at` 字段，未退群时为 `null`。若后台仍是缺少该字段的旧版，自动审批暂停，申请留给人工，避免把未知的退群状态当作未退群。

QQ 入群申请审批成功后，调用 `POST /api/v1/admin/qqbot/chat-group/bind`，提交匹配账号的 `qq_email`、申请中的 `group_id`、`member_id` 和 `qq_nickname`（申请人昵称）。按用户名匹配时也使用查询结果中的真实邮箱，不推算 QQ 邮箱。后台当前绑定接口仅接受 `@qq.com` 邮箱，群标识需与后台配置一致。

## 入群、退群记录

- 接收 `GROUP_MEMBER_ADD`、`GROUP_MEMBER_REMOVE`，只处理 `QGB_ALLOWED_GROUP_OPENIDS` 中的群。
- 打印事件日志，并将事件保存到现有 SQLite 数据库；后台「入退群记录」分页显示时间、群标识、成员标识和入群/退群，并可展开完整原始回调 JSON（含未知字段）。旧版未保存的原始回调不补造。
- 同一事件重复推送不会重复入库。记录按事件时间排序，重启后保留。
- 退群回调调用 `POST /api/v1/admin/qqbot/chat-group/leave`，提交回调中的 `member_id`。后台按成员标识记录退群时间，表示退出绑定状态，保留成员标识供追溯；时间由后台生成。入群回调只记日志和记录，不重复调用绑定接口。
- 绑定或退群接口失败会明确打印需人工跟进的错误，不重复审批、不伪报同步成功；当前不自动重试。退群同步不依赖本地数据库是否可用。这些事件不发送消息。

## 私聊绑定

程序启动时读取 QQ 现有全局自定义菜单，追加「绑定账号」按钮。已有菜单项保留；已存在绑定指令时不重复添加。菜单已满、读取失败或同名按钮冲突时打印错误，不覆盖菜单；用户仍可在私聊中发送 `/绑定`。

绑定码由 sub2api 系统后台生成。用户在机器人 C2C 私聊中点击「绑定账号」，输入 sub2api 生成的码，机器人再请求 sub2api 完成后台账号与 QQ 群的绑定；绑定结果以 sub2api 返回为准。

按钮使用官方 `send_message` 类型：点击将 `/绑定` 填入私聊输入框。C2C 中目前无法直接确认对应的群成员标识，私聊绑定仍提示暂未接通，不把私聊标识当作群成员标识提交。上述入群审批绑定和退群同步独立工作。

机器人管理后台不生成绑定码，也不提供本地绑定记录管理。旧版数据库中的本地绑定及绑定码表保留，不作为 sub2api 绑定依据。群聊消息不进入绑定流程，私聊内容不会发送给模型或写入日志。

## QQ 平台设置

需在 QQ 开放平台为应用开通并订阅：

- 群成员事件 `GROUP_MEMBER_EVENT (1<<24)`，包括入群、退群。
- 单聊消息 `GROUP_AND_C2C_EVENT (1<<25)`，接收 `C2C_MESSAGE_CREATE`。
- 若使用回调式按钮/快捷菜单：`INTERACTION (1<<26)`；绑定回调标识为 `bind_account`，仅接受 C2C 场景。
- 自定义菜单接口和单聊发送消息权限。

后台显示的群成员 `member_openid` 与绑定使用的私聊 `user_openid` 分别保存，不按字符串猜测两者属于同一人。

官方文档：[群成员加入](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_add.html)、[群成员退出](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_remove.html)、[自定义菜单](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/menu-panel/)、[单聊消息](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_message_create.html)。
