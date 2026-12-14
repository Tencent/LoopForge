import React, { useRef, useState } from "react";
import { uiText as t } from "./display-copy";
import HarnessIcon from "./HarnessIcon";
const flight = "/app/flight.svg";

// Static, local examples. Nothing here is a session, run, or model response.
function examples() {
  return [
    {
      id: "page",
      title: t("制作活动网页", "Design an event page"),
      label: t("周末飞行社 · 单页网站", "Flight club · Web page"),
      prompt: t(
        "为「周末飞行社」设计一个可直接预览的 HTML 活动页。使用清晨山脉与纸飞机插画，包含周六 09:00 的集合时间、湖畔公园的位置、三段活动安排和报名方式。兼顾手机和电脑，不接入真实报名服务。",
        "Build a responsive, self-contained HTML event page for Weekend Flight Club. Illustrate mountains and a paper plane at dawn. Include the Saturday 9 am meeting at Lakeside Park, three activities and how to sign up. Do not collect signups."
      ),
    },
    {
      id: "report",
      title: t("分析业务数据", "Analyze business data"),
      label: t("访问趋势 · 数据简报", "Visits · Weekly report"),
      prompt: t(
        "本周网站从周一到周日的访问量分别是 860、1040、920、1280、1360、1160、1780，上周总计 7000。请计算周环比，画出每日访问趋势，标出峰值，并列出两项需要进一步验证的原因。输出一份可分享的简报。",
        "Daily site visits this week were 860, 1040, 920, 1280, 1360, 1160 and 1780. Last week had 7000 visits. Chart daily traffic, calculate weekly growth, identify the peak and suggest two hypotheses to check in a shareable brief."
      ),
    },
    {
      id: "plan",
      title: t("拆解产品需求", "Plan a feature"),
      label: t("邀请成员 · 验收清单", "Team invites · Checklist"),
      prompt: t(
        "我们想让项目管理员通过邮件邀请新成员。请为我拆解第一版需求，按发送邀请、接受邀请、处理过期链接列出用户场景和可以逐项验证的验收清单。标出需要我决定的问题。",
        "Let project admins invite members by email. Break the first release into sending, accepting and handling expired links. Write testable acceptance criteria and flag any decisions I should make."
      ),
    },
  ];
}

const visits = [860, 1040, 920, 1280, 1360, 1160, 1780];

function Preview({ id, compact = false }) {
  if (id === "page") return (
    <div className="sample-page" style={{ backgroundImage: `url("${flight}")` }}>
      <b>{t("周末飞行社", "Flight club")}</b>
      <span>{t("周六 09:00 · 湖畔公园", "Sat 9 am · Lakeside Park")}</span>
      {!compact && <p>{t("集合签到　/　折纸工坊　/　自由试飞", "Check in   /   Fold   /   Fly")}</p>}
    </div>
  );
  if (id === "report") return (
    <div className="sample-report">
      <div><small>{t("本周访问量", "Weekly visits")}</small><b>8,400</b><span>↗ 20%</span></div>
      <div className="visit-chart" role="img" aria-label={visits.join(", ")}>
        {visits.map((value, i) => <i key={i} style={{ height: value / 18 + "%" }}>
          {!compact && <small>{value}</small>}</i>)}
      </div>
      {!compact && <p>{t("周日达到峰值，占全周访问量的 21.2%。可对比渠道来源和回访比例，核对增长来自哪里。", "Sunday made up 21.2% of visits. Compare traffic sources and return rates to understand the peak.")}</p>}
    </div>
  );
  const checks = [
    t("重复发送时只保留一封有效邀请", "Only one invitation stays valid after a resend"),
    t("接受邀请后可看到对应项目", "The project appears after acceptance"),
    t("链接过期后可申请重新发送", "An expired link offers a resend request"),
  ];
  return <div className="sample-plan"><div>
    <b>{t("邀请成员", "Team invites")}</b>
    {checks.map((check, i) => <span key={i}><i />{compact ? <em/> : check}</span>)}
    {!compact && <p>{t("待确认 · 邀请链接应在几天后失效？", "Open question · When should invitations expire?")}</p>}
  </div></div>;
}

export default function StartExamples({ onUse, children, draftPending = false }) {
  const dialog = useRef(null);
  const [current, setCurrent] = useState(null);
  const [tools, setTools] = useState(false);
  const tabs = useRef(null);
  const choices = [t("从示例开始", "Examples"), t("项目工具", "Project tools")];
  return (
    <section className="start-examples" aria-label={t("快速开始", "Quick start")}>
      <div className="example-caption">
        <div className="start-tabs" ref={tabs} role="tablist" aria-label={t("选择起点", "Start with")}>
          {choices.map((label, index) => (
            <button type="button" role="tab" key={index} id={`start-tab-${index}`}
              aria-selected={Number(tools) === index} aria-controls={`start-pane-${index}`}
              tabIndex={Number(tools) === index ? 0 : -1}
              onClick={() => setTools(!!index)}
              onKeyDown={(event) => {
                if (!["ArrowRight", "ArrowLeft", "Home", "End"].includes(event.key)) return;
                event.preventDefault();
                const next = event.key === "Home" ? 0 : event.key === "End" ? 1 : 1 - index;
                setTools(!!next);
                tabs.current.children[next].focus();
              }}>{label}</button>
          ))}
        </div>
        {!tools && <span>{t("点击预览，无需配置", "Preview without setup")}</span>}
      </div>
      <div role="tabpanel" id="start-pane-0" aria-labelledby="start-tab-0" hidden={tools}>
        <div className="example-row">
        {examples().map((item) => (
          <button type="button" key={item.id} aria-haspopup="dialog" aria-label={item.title}
            onClick={() => {
              setCurrent(item);
              dialog.current.showModal();
            }}>
            <div className="sample-canvas" aria-hidden="true"><Preview id={item.id} compact /></div>
            <span className="sample-title">{item.title}<HarnessIcon name="chevron-right" size={15} /></span>
          </button>
        ))}
        </div>
      </div>
      <div role="tabpanel" id="start-pane-1" aria-labelledby="start-tab-1" hidden={!tools}>
        <div className="workspace-actions">{children}</div>
      </div>
      <dialog className="example-dialog" ref={dialog} aria-labelledby="sample-label"
        onClose={() => setCurrent(null)}
        onClick={event => { if (event.target === dialog.current) dialog.current.close(); }}>
        {current && <div>
          <header><b id="sample-label">{current.label}</b>
            <button type="button" aria-label={t("关闭示例", "Close example")} onClick={() => dialog.current.close()}>
              <HarnessIcon name="close" size={18}/>
            </button>
          </header>
          <div className="sample-canvas"><Preview id={current.id} /></div>
          <strong>{t("试试这样提问", "Try this prompt")}</strong>
          <p>{current.prompt}</p>
          <footer>
            <span>{t("静态示例 · 填入后可编辑，不会自动发送", "Sample only · Edit before sending")}</span>
            <button type="button" disabled={draftPending} onClick={() => { dialog.current.close(); onUse(current); }}>
              {t("填入对话框", "Use prompt")}
              <HarnessIcon name="chevron-right" size={15}/>
            </button>
          </footer>
        </div>}
      </dialog>
    </section>
  );
}
