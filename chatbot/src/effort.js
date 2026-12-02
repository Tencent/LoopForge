import { t } from "./i18n.js";

const levels = {
  none: { label: "关闭", icon: "sparkles", detail: "不使用额外推理。" },
  thinking: { label: "开启", icon: "brain", detail: "开启思考模式。" },
  minimal: { label: "最低", icon: "effort-low", detail: "只做最少推理，优先尽快返回。" },
  low: { label: "低", icon: "effort-low", detail: "优先响应速度，适合简单问题。" },
  medium: { label: "中", icon: "effort-medium", detail: "兼顾响应速度与推理深度。" },
  high: { label: "高", icon: "brain", detail: "更充分地推理，适合复杂问题。" },
  xhigh: { label: "更高", icon: "search", detail: "投入更多推理时间，适合困难任务。" },
  max: { label: "最高", icon: "effort-max", detail: "使用模型支持的最高思考强度，耗时可能更长。" },
  ultra: { label: "极致", icon: "effort-max", detail: "使用极致推理强度，耗时可能更长。" },
  ultracode: { label: "极致", icon: "effort-max", detail: "使用模型的 ultracode 思考强度，耗时可能更长。" },
};

const englishLevels = {
  none: ["Off", "Do not use extra reasoning."],
  thinking: ["On", "Enable thinking mode."],
  minimal: ["Minimal", "Use minimal reasoning for a faster response."],
  low: ["Low", "Prioritize speed for simple questions."],
  medium: ["Medium", "Balance speed and reasoning depth."],
  high: ["High", "Use deeper reasoning for complex questions."],
  xhigh: ["Extra high", "Spend more time reasoning about difficult tasks."],
  max: ["Maximum", "Use the model's highest supported reasoning effort; this may take longer."],
  ultra: ["Ultra", "Use ultra reasoning effort; this may take longer."],
  ultracode: ["Ultra", "Use the model's ultracode reasoning effort; this may take longer."],
};

export function modelEffort(model, value) {
  return model?.efforts?.includes(value) ? value : "";
}

export function knownEffort(value) {
  return typeof value === "string" && Object.hasOwn(levels, value) ? value : "";
}

export function effortOptions(model) {
  return [
    { id: "", label: t("默认", "Default"), icon: "sparkles", detail: t("使用当前模型的默认思考强度。", "Use the current model's default reasoning effort.") },
    ...(model?.efforts || []).filter(knownEffort).map((id) => ({
      id, ...levels[id], label: t(levels[id].label, englishLevels[id][0]), detail: t(levels[id].detail, englishLevels[id][1]),
    })),
  ];
}
