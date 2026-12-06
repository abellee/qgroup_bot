# QQ 群机器人

入群审批、群聊模型回复和管理后台沿用现有配置，见 `config.example.env`。

## 入群申请

精确匹配后台邮箱或用户名后，先查询该用户已完成的余额充值订单。有已支付完成的充值记录就通过活动检查，无需再检查访问记录；未充值的继续按原有非公告活动规则判断。禁用账号、成员邀请、查无账号等原有人工处理规则保留。支付订单接口不可用时，仍可按已有活动记录放行，没有足够证据则留待人工处理。

## 入群、退群记录

- 接收 `GROUP_MEMBER_ADD`、`GROUP_MEMBER_REMOVE`，只处理 `QGB_ALLOWED_GROUP_OPENIDS` 中的群。
- 打印事件日志，并将事件保存到现有 SQLite 数据库；后台「入退群记录」分页显示时间、群标识、成员标识和入群/退群，并可展开完整原始回调 JSON（含未知字段）。旧版未保存的原始回调不补造。
- 同一事件重复推送不会重复入库。记录按事件时间排序，重启后保留。
- 这些事件不发送消息，不改变绑定或审批规则。

## 私聊绑定

程序启动时读取 QQ 现有全局自定义菜单，追加「绑定账号」按钮。已有菜单项保留；已存在绑定指令时不重复添加。菜单已满、读取失败或同名按钮冲突时打印错误，不覆盖菜单；用户仍可在私聊中发送 `/绑定`。

在机器人管理后台「QQ 绑定」点击「生成绑定码」，不需要选择或登录某个 sub2api 用户账号。完整码仅在生成时显示一次，24 小时有效，只能使用一次。管理后台可查看使用状态、绑定时间和 QQ 用户标识。

按钮使用官方 `send_message` 类型：点击将 `/绑定` 填入私聊输入框，用户发送后，机器人提示输入绑定码。5 分钟内发送有效码完成绑定。每个 QQ 只能绑定一次，每个码也只能被一个 QQ 使用；数据库只保存码的哈希和部分提示字符。

绑定和待输入状态保存到 SQLite，退群和重启不清除。已有邮箱绑定继续保留，新绑定不再接收邮箱，也不关联 sub2api 用户账号。群聊消息不进入绑定流程，绑定码不会发送给模型或写入日志。绑定仅记录码与 QQ 的关联，不提供账号操作权限。

## QQ 平台设置

需在 QQ 开放平台为应用开通并订阅：

- 群成员事件 `GROUP_MEMBER_EVENT (1<<24)`，包括入群、退群。
- 单聊消息 `GROUP_AND_C2C_EVENT (1<<25)`，接收 `C2C_MESSAGE_CREATE`。
- 若使用回调式按钮/快捷菜单：`INTERACTION (1<<26)`；绑定回调标识为 `bind_account`，仅接受 C2C 场景。
- 自定义菜单接口和单聊发送消息权限。

后台显示的群成员 `member_openid` 与绑定使用的私聊 `user_openid` 分别保存，不按字符串猜测两者属于同一人。

官方文档：[群成员加入](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_add.html)、[群成员退出](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_remove.html)、[自定义菜单](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/menu-panel/)、[单聊消息](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_message_create.html)。
