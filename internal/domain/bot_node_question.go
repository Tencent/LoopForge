package domain

import "agentflow/internal/locale"

// NodeAnswerHint tells a chat how to answer a node question. DingTalk does
// not report which message a reply quotes, so it only offers the prefix.
func NodeAnswerHint(channel, chatType string, languages ...locale.Language) string {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	if lang == locale.English {
		hint := "Send “Answer: your answer”"
		if chatType == "group" {
			hint = "Mention the bot and send “Answer: your answer”"
		}
		if channel != BotChannelDingTalk {
			hint += " or reply to this message"
		}
		return hint + ". The node will continue with your answer."
	}
	if lang == locale.Vietnamese {
		hint := "Gửi «Trả lời: câu trả lời của bạn»"
		if chatType == "group" {
			hint = "Nhắc @Bot và gửi «Trả lời: câu trả lời của bạn»"
		}
		if channel != BotChannelDingTalk {
			hint += " hoặc trả lời trực tiếp tin nhắn này"
		}
		return "Cách trả lời: " + hint + ". Bước sẽ tiếp tục với câu trả lời của bạn."
	}
	hint := "发送「回答：你的答案」"
	if chatType == "group" {
		hint = "@我 发送「回答：你的答案」"
	}
	if channel != BotChannelDingTalk {
		hint += "，或引用本条消息回复"
	}
	return "回答方式：" + hint + "。答案会提交给这个节点，节点按流程继续。"
}
