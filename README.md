# QQ 群机器人

入群审批、群聊模型回复和管理后台沿用现有配置，见 `config.example.env`。

## 入群、退群记录

- 接收 `GROUP_MEMBER_ADD`、`GROUP_MEMBER_REMOVE`，只处理 `QGB_ALLOWED_GROUP_OPENIDS` 中的群。
- 打印事件日志，并将事件保存到现有 SQLite 数据库；后台「入退群记录」分页显示时间、群标识、成员标识和入群/退群。
- 同一事件重复推送不会重复入库。记录按事件时间排序，重启后保留。
- 这些事件不发送消息，不改变绑定或审批规则。

## 私聊绑定

程序启动时读取 QQ 现有全局自定义菜单，追加「绑定账号」按钮。已有菜单项保留；已存在绑定指令时不重复添加。菜单已满、读取失败或同名按钮冲突时打印错误，不覆盖菜单；用户仍可在私聊中发送 `/绑定`。

按钮使用官方 `send_message` 类型：点击将 `/绑定` 填入私聊输入框，用户发送后，机器人提示输入后台邮箱。5 分钟内发送完整邮箱，按后台返回的邮箱精确匹配，存在且没有绑定时即完成绑定；不要求满足入群审批的活跃条件。

每个私聊 QQ 用户标识只能绑定一个后台用户，每个后台用户 ID、邮箱也只能绑定一次。绑定和待输入状态保存到 SQLite，绑定不会因退群或重启被清除。群聊消息不进入绑定流程，私聊邮箱不发送给模型。

按当前需求只检查邮箱是否存在，不发验证码，因此不验证邮箱归属。绑定仅建立关联，不提供后台登录或账号操作权限。

## QQ 平台设置

需在 QQ 开放平台为应用开通并订阅：

- 群成员事件 `GROUP_MEMBER_EVENT (1<<24)`，包括入群、退群。
- 单聊消息 `GROUP_AND_C2C_EVENT (1<<25)`，接收 `C2C_MESSAGE_CREATE`。
- 若使用回调式按钮/快捷菜单：`INTERACTION (1<<26)`；绑定回调标识为 `bind_account`，仅接受 C2C 场景。
- 自定义菜单接口和单聊发送消息权限。

后台显示的群成员 `member_openid` 与绑定使用的私聊 `user_openid` 分别保存，不按字符串猜测两者属于同一人。

官方文档：[群成员加入](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_add.html)、[群成员退出](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_remove.html)、[自定义菜单](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/menu-panel/)、[单聊消息](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_message_create.html)。
