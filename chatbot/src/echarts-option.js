// Pure helpers for rendering model-written ECharts options in chat. The model
// often writes JSON-like JavaScript: comments, trailing commas, unquoted keys,
// single-quoted strings and function formatters. Clean those before parsing,
// then apply the shared chart layout contract used by the workbench.

export const ECHARTS_THEME_LIGHT = "loopforge-light";
export const ECHARTS_THEME_DARK = "loopforge-dark";

export const AI_CHART_HEIGHT = 400;
const TOOLBAR_RESERVE_PX = 148;
const AI_TOOLBAR_SAFE_TOP = 12;
const TITLE_BLOCK_PX = 36;
const TITLE_TO_GRID_GAP = 24;
const LEGEND_BAND_PX = 22;

export const AI_LEGEND_LAYOUT = {
  orient: "horizontal",
  align: "right",
  left: "auto",
  right: TOOLBAR_RESERVE_PX,
  top: AI_TOOLBAR_SAFE_TOP,
  bottom: "auto",
  type: "scroll",
  width: "52%",
  itemGap: 12,
  itemWidth: 12,
  itemHeight: 8,
  icon: "roundRect",
  pageIconSize: 10,
  pageButtonItemGap: 4,
  pageButtonGap: 6,
};

export const AI_PIE_LEGEND_LAYOUT = {
  orient: "vertical",
  left: "auto",
  right: 12,
  top: "middle",
  bottom: "auto",
  itemGap: 10,
  itemWidth: 10,
  itemHeight: 8,
  icon: "roundRect",
  type: "scroll",
  pageIconSize: 10,
  pageButtonItemGap: 4,
  pageButtonGap: 6,
};

const PALETTE = [
  "#7b61ff",
  "#3b82f6",
  "#14b8a6",
  "#22c55e",
  "#f59e0b",
  "#ef4444",
  "#ec4899",
  "#64748b",
];

const THEME_COLORS = {
  light: {
    text: "#191c1f",
    muted: "#6f6f79",
    line: "#ededee",
    split: "#f0f0f0",
    tooltipBg: "#ffffff",
    tooltipBorder: "#ededee",
  },
  dark: {
    text: "#e7e7e8",
    muted: "#a1a1aa",
    line: "#303030",
    split: "#303030",
    tooltipBg: "#222222",
    tooltipBorder: "#303030",
  },
};

function themeColors(isDark) {
  return isDark ? THEME_COLORS.dark : THEME_COLORS.light;
}

export function buildEChartsTheme(isDark = false) {
  const colors = themeColors(isDark);
  const axis = {
    axisLine: { lineStyle: { color: colors.line } },
    axisTick: { lineStyle: { color: colors.line } },
    axisLabel: { color: colors.muted },
    splitLine: { lineStyle: { color: colors.split } },
  };
  return {
    color: PALETTE,
    backgroundColor: "transparent",
    textStyle: { color: colors.text },
    title: {
      textStyle: { color: colors.text },
      subtextStyle: { color: colors.muted },
    },
    legend: {
      ...AI_LEGEND_LAYOUT,
      textStyle: { color: colors.muted },
    },
    tooltip: {
      backgroundColor: colors.tooltipBg,
      borderColor: colors.tooltipBorder,
      textStyle: { color: colors.text },
    },
    categoryAxis: axis,
    valueAxis: axis,
    logAxis: axis,
    timeAxis: axis,
  };
}

export function removeComments(code) {
  if (!code) return "";
  const text = String(code);
  let result = "";
  let i = 0;
  let inString = false;
  let stringChar = "";
  let escapeNext = false;

  while (i < text.length) {
    const char = text[i];
    const next = text[i + 1];
    if (escapeNext) {
      result += char;
      escapeNext = false;
      i++;
      continue;
    }
    if (char === "\\") {
      result += char;
      escapeNext = true;
      i++;
      continue;
    }
    if ((char === '"' || char === "'" || char === "`") && !escapeNext) {
      if (!inString) {
        inString = true;
        stringChar = char;
      } else if (char === stringChar) {
        inString = false;
        stringChar = "";
      }
      result += char;
      i++;
      continue;
    }
    if (inString) {
      result += char;
      i++;
      continue;
    }
    if (char === "/" && next === "/") {
      while (i < text.length && text[i] !== "\n") i++;
      if (i < text.length && text[i] === "\n") {
        result += "\n";
        i++;
      }
      continue;
    }
    if (char === "/" && next === "*") {
      i += 2;
      while (i < text.length) {
        if (text[i] === "*" && text[i + 1] === "/") {
          i += 2;
          break;
        }
        i++;
      }
      continue;
    }
    result += char;
    i++;
  }
  return result;
}

function skipBalanced(code, openIndex, openChar, closeChar) {
  let depth = 0;
  let inString = false;
  let stringChar = "";
  let escapeNext = false;
  for (let i = openIndex; i < code.length; i++) {
    const char = code[i];
    if (escapeNext) {
      escapeNext = false;
      continue;
    }
    if (char === "\\") {
      escapeNext = true;
      continue;
    }
    if ((char === '"' || char === "'" || char === "`") && !escapeNext) {
      if (!inString) {
        inString = true;
        stringChar = char;
      } else if (char === stringChar) {
        inString = false;
        stringChar = "";
      }
      continue;
    }
    if (inString) continue;
    if (char === openChar) depth++;
    else if (char === closeChar) {
      depth--;
      if (depth === 0) return i + 1;
    }
  }
  return -1;
}

// Replace function and arrow-function properties with null so the rest of the
// option still parses; ECharts falls back to its default formatter.
export function stripJsFunctions(code) {
  if (!code) return "";
  const text = String(code);
  let result = "";
  let i = 0;
  let inString = false;
  let stringChar = "";
  let escapeNext = false;
  const skipWhitespace = (from) => {
    let j = from;
    while (j < text.length && /\s/.test(text[j])) j++;
    return j;
  };

  while (i < text.length) {
    const char = text[i];
    if (escapeNext) {
      result += char;
      escapeNext = false;
      i++;
      continue;
    }
    if (char === "\\") {
      result += char;
      escapeNext = true;
      i++;
      continue;
    }
    if ((char === '"' || char === "'" || char === "`") && !escapeNext) {
      if (!inString) {
        inString = true;
        stringChar = char;
      } else if (char === stringChar) {
        inString = false;
        stringChar = "";
      }
      result += char;
      i++;
      continue;
    }
    if (inString) {
      result += char;
      i++;
      continue;
    }
    if (char !== ":") {
      result += char;
      i++;
      continue;
    }

    result += ":";
    i++;
    let j = skipWhitespace(i);
    if (text.slice(j, j + 8) === "function" && /[\s(]/.test(text[j + 8] || "")) {
      j += 8;
      j = skipWhitespace(j);
      if (/[a-zA-Z_$]/.test(text[j] || "")) {
        while (j < text.length && /[a-zA-Z0-9_$]/.test(text[j])) j++;
        j = skipWhitespace(j);
      }
      if (text[j] === "(") {
        j = skipBalanced(text, j, "(", ")");
        if (j < 0) {
          result += text.slice(i);
          break;
        }
        j = skipWhitespace(j);
      }
      if (text[j] === "{") {
        j = skipBalanced(text, j, "{", "}");
        if (j < 0) {
          result += text.slice(i);
          break;
        }
      }
      result += " null";
      i = j;
      continue;
    }

    const arrowStart = j;
    let arrowEnd = -1;
    if (text[j] === "(") {
      const afterParams = skipBalanced(text, j, "(", ")");
      if (afterParams > 0) {
        const afterWs = skipWhitespace(afterParams);
        if (text.slice(afterWs, afterWs + 2) === "=>") arrowEnd = afterWs + 2;
      }
    } else if (/[a-zA-Z_$]/.test(text[j] || "")) {
      let k = j + 1;
      while (k < text.length && /[a-zA-Z0-9_$]/.test(text[k])) k++;
      const afterWs = skipWhitespace(k);
      if (text.slice(afterWs, afterWs + 2) === "=>") arrowEnd = afterWs + 2;
    }

    if (arrowEnd > 0) {
      let k = skipWhitespace(arrowEnd);
      if (text[k] === "{") {
        k = skipBalanced(text, k, "{", "}");
        if (k < 0) {
          result += text.slice(i);
          break;
        }
      } else {
        let parens = 0;
        let braces = 0;
        let brackets = 0;
        let exprInString = false;
        let exprStringChar = "";
        let exprEscape = false;
        while (k < text.length) {
          const c = text[k];
          if (exprEscape) {
            exprEscape = false;
            k++;
            continue;
          }
          if (c === "\\") {
            exprEscape = true;
            k++;
            continue;
          }
          if ((c === '"' || c === "'" || c === "`") && !exprEscape) {
            if (!exprInString) {
              exprInString = true;
              exprStringChar = c;
            } else if (c === exprStringChar) {
              exprInString = false;
              exprStringChar = "";
            }
            k++;
            continue;
          }
          if (exprInString) {
            k++;
            continue;
          }
          if (c === "(") parens++;
          else if (c === ")") {
            if (parens === 0) break;
            parens--;
          } else if (c === "{") braces++;
          else if (c === "}") {
            if (braces === 0) break;
            braces--;
          } else if (c === "[") brackets++;
          else if (c === "]") {
            if (brackets === 0) break;
            brackets--;
          } else if (c === "," && parens === 0 && braces === 0 && brackets === 0) {
            break;
          }
          k++;
        }
      }
      if (k > 0) {
        result += " null";
        i = k;
        continue;
      }
      result += text.slice(i, arrowStart);
      i = arrowStart;
      continue;
    }
  }
  return result;
}

export function removeTrailingCommas(code) {
  if (!code) return "";
  const text = String(code);
  let result = "";
  let inString = false;
  let stringChar = "";
  let escapeNext = false;
  for (let i = 0; i < text.length; i++) {
    const char = text[i];
    if (escapeNext) {
      result += char;
      escapeNext = false;
      continue;
    }
    if (char === "\\") {
      result += char;
      escapeNext = true;
      continue;
    }
    if ((char === '"' || char === "'") && !escapeNext) {
      if (!inString) {
        inString = true;
        stringChar = char;
      } else if (char === stringChar) {
        inString = false;
        stringChar = "";
      }
      result += char;
      continue;
    }
    if (inString) {
      result += char;
      continue;
    }
    if (char === ",") {
      let j = i + 1;
      while (j < text.length && /\s/.test(text[j])) j++;
      if (text[j] === "}" || text[j] === "]") continue;
    }
    result += char;
  }
  return result;
}

function convertSingleQuotedStrings(code) {
  let result = "";
  let inString = false;
  let stringChar = "";
  for (let i = 0; i < code.length; i++) {
    const char = code[i];
    if (inString) {
      if (char === "\\") {
        const next = code[i + 1];
        if (next === undefined) {
          result += char;
          continue;
        }
        if (stringChar === "'" && next === "'") {
          result += "'";
          i++;
          continue;
        }
        if (stringChar === "'" && next === '"') {
          result += '\\"';
          i++;
          continue;
        }
        result += char + next;
        i++;
        continue;
      }
      if (char === stringChar) {
        result += '"';
        inString = false;
        stringChar = "";
        continue;
      }
      if (stringChar === "'" && char === '"') {
        result += '\\"';
        continue;
      }
      result += char;
      continue;
    }
    if (char === "'") {
      inString = true;
      stringChar = "'";
      result += '"';
      continue;
    }
    if (char === '"') {
      inString = true;
      stringChar = '"';
    }
    result += char;
  }
  return result;
}

function quoteUnquotedKeys(code) {
  const hasUnquotedKeys = /[{,]\s*[a-zA-Z_$][a-zA-Z0-9_$]*\s*:/.test(code);
  if (!hasUnquotedKeys) return convertSingleQuotedStrings(code);
  const replacements = [];
  let inString = false;
  let stringChar = "";
  let escapeNext = false;
  for (let i = 0; i < code.length; i++) {
    const char = code[i];
    if (escapeNext) {
      escapeNext = false;
      continue;
    }
    if (char === "\\") {
      escapeNext = true;
      continue;
    }
    if ((char === '"' || char === "'" || char === "`") && !escapeNext) {
      if (!inString) {
        inString = true;
        stringChar = char;
      } else if (char === stringChar) {
        inString = false;
        stringChar = "";
      }
      continue;
    }
    if (inString) continue;
    if ((char === "{" || char === ",") && i + 1 < code.length) {
      let j = i + 1;
      while (j < code.length && /\s/.test(code[j])) j++;
      if (j < code.length && /[a-zA-Z_$]/.test(code[j])) {
        const keyStart = j;
        let keyName = "";
        while (j < code.length && /[a-zA-Z0-9_$]/.test(code[j])) {
          keyName += code[j];
          j++;
        }
        while (j < code.length && /\s/.test(code[j])) j++;
        if (j < code.length && code[j] === ":") {
          replacements.push({
            start: keyStart,
            end: keyStart + keyName.length,
            text: `"${keyName}"`,
          });
        }
      }
    }
  }
  let result = code;
  for (let index = replacements.length - 1; index >= 0; index--) {
    const { start, end, text } = replacements[index];
    result = result.slice(0, start) + text + result.slice(end);
  }
  return convertSingleQuotedStrings(result);
}

export function convertJsToJson(code) {
  if (!code) return "";
  let text = String(code).trim();
  text = text.replace(/^(?:const|let|var)\s+\w+\s*=\s*/i, "");
  text = text.replace(/^\w+\s*=\s*/, "");
  text = text.trim();
  return quoteUnquotedKeys(text);
}

export function extractValidJSON(codeContent) {
  if (!codeContent) return "";
  let cleaned = String(codeContent).trim();
  cleaned = cleaned.replace(/^`{1,3}|`{1,3}$/g, "").trim();
  cleaned = cleaned.replace(/^\n+|\n+$/g, "").trim();
  cleaned = removeComments(cleaned);

  const firstLine = cleaned.match(/^(\w+)\s*[=\n]/);
  if (firstLine?.[1] && !firstLine[1].match(/^[{\[]/)) {
    cleaned = cleaned.slice(firstLine[0].length).trim();
  }

  const startIndex = cleaned.search(/[{\[]/);
  if (startIndex === -1) return "";
  let jsonContent = cleaned.slice(startIndex);

  let braces = 0;
  let brackets = 0;
  let inString = false;
  let stringChar = "";
  let escapeNext = false;
  let endIndex = -1;
  const startChar = jsonContent[0];
  for (let i = 0; i < jsonContent.length; i++) {
    const char = jsonContent[i];
    if (escapeNext) {
      escapeNext = false;
      continue;
    }
    if (char === "\\") {
      escapeNext = true;
      continue;
    }
    if ((char === '"' || char === "'") && !escapeNext) {
      if (!inString) {
        inString = true;
        stringChar = char;
      } else if (char === stringChar) {
        inString = false;
        stringChar = "";
      }
      continue;
    }
    if (inString) continue;
    if (char === "{") braces++;
    else if (char === "}") {
      braces--;
      if (braces === 0 && brackets === 0) {
        endIndex = i + 1;
        break;
      }
    } else if (char === "[") brackets++;
    else if (char === "]") {
      brackets--;
      if (braces === 0 && brackets === 0) {
        endIndex = i + 1;
        break;
      }
    }
  }
  if (endIndex > 0) {
    jsonContent = jsonContent.slice(0, endIndex).trim();
  } else if (startChar === "{") {
    const lastBrace = jsonContent.lastIndexOf("}");
    if (lastBrace > 0) jsonContent = jsonContent.slice(0, lastBrace + 1).trim();
  } else if (startChar === "[") {
    const lastBracket = jsonContent.lastIndexOf("]");
    if (lastBracket > 0) jsonContent = jsonContent.slice(0, lastBracket + 1).trim();
  }

  jsonContent = jsonContent.replace(/;\s*$/, "").trim();
  jsonContent = stripJsFunctions(jsonContent);
  jsonContent = removeTrailingCommas(jsonContent);
  jsonContent = convertJsToJson(jsonContent);
  jsonContent = removeTrailingCommas(jsonContent);
  try {
    JSON.parse(jsonContent);
    return jsonContent;
  } catch {
    jsonContent = jsonContent.replace(/[,\s]*$/, "").trim();
    jsonContent = removeTrailingCommas(jsonContent);
    try {
      JSON.parse(jsonContent);
      return jsonContent;
    } catch {
      return "";
    }
  }
}

export function validateAndCleanJSON(jsonString) {
  if (!jsonString) return "";
  try {
    JSON.parse(jsonString);
    return String(jsonString).trim();
  } catch {
    return extractValidJSON(jsonString);
  }
}

const isLegendEdgeSet = (value) => value != null && value !== "auto";

// ECharts 6: top/bottom and left/right both set can misplace the legend.
export function resolveLegendPosition(legend) {
  if (!legend || typeof legend !== "object") return legend;
  const next = { ...legend };
  if (next.top === "center") next.top = "middle";
  if (isLegendEdgeSet(next.bottom) && !isLegendEdgeSet(next.top)) {
    next.top = "auto";
  } else if (next.top === "bottom") {
    next.top = "auto";
    if (!isLegendEdgeSet(next.bottom)) next.bottom = 0;
  } else if (isLegendEdgeSet(next.top) && !isLegendEdgeSet(next.bottom)) {
    next.bottom = "auto";
  } else if (isLegendEdgeSet(next.top) && isLegendEdgeSet(next.bottom)) {
    if (next.top === 0 || next.top === "0" || next.top === "top") {
      next.top = "auto";
    } else {
      next.bottom = "auto";
    }
  }
  if (isLegendEdgeSet(next.right) && !isLegendEdgeSet(next.left)) {
    next.left = "auto";
  } else if (isLegendEdgeSet(next.left) && !isLegendEdgeSet(next.right)) {
    next.right = "auto";
  } else if (isLegendEdgeSet(next.right) && isLegendEdgeSet(next.left)) {
    if (next.left === "center") next.left = "auto";
    else next.right = "auto";
  }
  return next;
}

function isPieChart(option) {
  const series = option?.series;
  const list = Array.isArray(series) ? series : series ? [series] : [];
  return list.some((item) => item && item.type === "pie");
}

function isExplicitLeftVerticalLegend(src) {
  if (!src || typeof src !== "object" || src.orient !== "vertical") return false;
  return (
    src.left === "left" ||
    src.left === 0 ||
    src.left === "0" ||
    (typeof src.left === "number" && src.left < 80)
  );
}

function shiftPieSeriesForLegend(option) {
  if (!option?.series) return;
  const shiftOne = (series) => {
    if (!series || series.type !== "pie") return series;
    const center = series.center;
    const x = Array.isArray(center) ? center[0] : null;
    const isDefaultCenter =
      x == null || x === "50%" || x === "50" || x === 50;
    if (!isDefaultCenter) return series;
    return {
      ...series,
      center: [
        "38%",
        Array.isArray(center) && center[1] != null ? center[1] : "55%",
      ],
    };
  };
  option.series = Array.isArray(option.series)
    ? option.series.map(shiftOne)
    : shiftOne(option.series);
}

function polishLegendStyle(legend) {
  if (!legend || typeof legend !== "object") return legend;
  const isVertical = legend.orient === "vertical";
  return {
    ...legend,
    itemGap: legend.itemGap ?? (isVertical ? 8 : 12),
    itemWidth: legend.itemWidth ?? 12,
    itemHeight: legend.itemHeight ?? 8,
    icon: legend.icon || "roundRect",
    pageIconSize: legend.pageIconSize ?? 10,
    pageButtonItemGap: legend.pageButtonItemGap ?? 4,
    textStyle: {
      fontSize: 11,
      fontWeight: 400,
      lineHeight: 16,
      ...(isVertical ? { overflow: "truncate", width: 108 } : {}),
      ...(legend.textStyle || {}),
    },
    pageTextStyle: {
      fontSize: 10,
      ...(legend.pageTextStyle || {}),
    },
  };
}

function polishTitleStyle(title) {
  const next = { ...title };
  next.left = 14;
  next.right = "auto";
  next.top = 12;
  next.bottom = "auto";
  next.padding = [0, TOOLBAR_RESERVE_PX + 180, 0, 0];
  next.textStyle = {
    fontSize: 14,
    fontWeight: 600,
    lineHeight: 22,
    ...(next.textStyle || {}),
  };
  if (next.subtext && !next.subtextStyle) {
    next.subtextStyle = { fontSize: 12, fontWeight: 400 };
  } else if (next.subtextStyle) {
    next.subtextStyle = { fontSize: 12, fontWeight: 400, ...next.subtextStyle };
  }
  if (next.itemGap == null) next.itemGap = 4;
  return next;
}

export function mergeAiChartOption(themeConfig = {}, option = {}) {
  const merged = { ...themeConfig, ...option };
  if (option.legend === false) {
    merged.legend = false;
    return merged;
  }
  const themeLegend =
    themeConfig.legend && typeof themeConfig.legend === "object"
      ? themeConfig.legend
      : {};
  const optionLegend =
    option.legend && typeof option.legend === "object" ? option.legend : {};
  if (isPieChart(option) || isExplicitLeftVerticalLegend(optionLegend)) {
    merged.legend = {
      textStyle: {
        ...(themeLegend.textStyle || {}),
        ...(optionLegend.textStyle || {}),
      },
      ...optionLegend,
    };
  } else {
    merged.legend = {
      ...themeLegend,
      ...optionLegend,
      textStyle: {
        ...(themeLegend.textStyle || {}),
        ...(optionLegend.textStyle || {}),
      },
    };
  }
  return merged;
}

export function normalizeAiChartLayout(option) {
  if (!option || typeof option !== "object") return option;
  const next = { ...option };
  next.backgroundColor = "transparent";

  const hasTitleText = Boolean(
    next.title &&
      ((typeof next.title === "object" &&
        (next.title.text || next.title.subtext)) ||
        (typeof next.title === "string" && next.title)),
  );
  if (hasTitleText) {
    const rawTitle =
      typeof next.title === "object" ? next.title : { text: next.title };
    next.title = polishTitleStyle(rawTitle);
  }

  let legendAtBottom = false;
  let legendInTopBand = false;
  let legendOnRightColumn = false;
  const isPie = isPieChart(next);
  const legendSrc = next.legend;
  if (legendSrc !== false) {
    const src =
      typeof legendSrc === "object" && legendSrc ? legendSrc : {};
    let legend;
    if (isPie) {
      const wantBottom =
        src.top === "bottom" ||
        (isLegendEdgeSet(src.bottom) && !isLegendEdgeSet(src.top));
      legend = resolveLegendPosition({
        ...AI_PIE_LEGEND_LAYOUT,
        ...src,
        orient: "vertical",
        left: "auto",
        right:
          isLegendEdgeSet(src.right) &&
          src.right !== AI_LEGEND_LAYOUT.right
            ? src.right
            : AI_PIE_LEGEND_LAYOUT.right,
        top: wantBottom ? "auto" : "middle",
        bottom: wantBottom
          ? isLegendEdgeSet(src.bottom)
            ? src.bottom
            : 10
          : "auto",
        itemGap: src.itemGap ?? AI_PIE_LEGEND_LAYOUT.itemGap,
      });
      shiftPieSeriesForLegend(next);
      legendOnRightColumn = !wantBottom;
    } else if (isExplicitLeftVerticalLegend(src)) {
      legend = resolveLegendPosition({ ...src, orient: "vertical" });
    } else {
      legend = resolveLegendPosition({
        ...AI_LEGEND_LAYOUT,
        show: src.show !== false,
        data: src.data,
        selected: src.selected,
        formatter: src.formatter,
        textStyle: src.textStyle,
        pageTextStyle: src.pageTextStyle,
        left: "auto",
        right: AI_LEGEND_LAYOUT.right,
        top: AI_LEGEND_LAYOUT.top,
        bottom: "auto",
        orient: "horizontal",
        align: "right",
        type: "scroll",
        width: AI_LEGEND_LAYOUT.width,
        itemGap: AI_LEGEND_LAYOUT.itemGap,
        itemWidth: AI_LEGEND_LAYOUT.itemWidth,
        itemHeight: AI_LEGEND_LAYOUT.itemHeight,
        icon: AI_LEGEND_LAYOUT.icon,
      });
      delete legend.height;
      legendInTopBand = true;
    }
    next.legend = polishLegendStyle(legend);
    legendAtBottom =
      isLegendEdgeSet(next.legend.bottom) || next.legend.top === "bottom";
  }

  if (isPie) return next;

  const grid = {
    containLabel: true,
    left: 12,
    right: legendOnRightColumn ? 148 : 16,
    bottom: legendAtBottom ? 36 : 12,
    ...(next.grid || {}),
  };
  const minTop =
    (hasTitleText ? TITLE_BLOCK_PX + TITLE_TO_GRID_GAP : 28) +
    (legendInTopBand ? LEGEND_BAND_PX : 0);
  const currentTop =
    typeof grid.top === "number"
      ? grid.top
      : typeof grid.top === "string" && /^\d+(\.\d+)?$/.test(grid.top.trim())
        ? Number(grid.top)
        : null;
  if (typeof grid.top === "string" && grid.top.includes("%")) {
    grid.top = Math.max(minTop, 72);
  } else if (currentTop == null || currentTop < minTop) {
    grid.top = minTop;
  }

  const rightNum =
    typeof grid.right === "number"
      ? grid.right
      : typeof grid.right === "string" &&
          /^\d+(\.\d+)?$/.test(grid.right.trim())
        ? Number(grid.right)
        : null;
  if (!legendOnRightColumn) {
    if (typeof grid.right === "string" && grid.right.includes("%")) {
      grid.right = 16;
    } else if (rightNum != null && rightNum > 40) {
      grid.right = 16;
    }
  } else {
    const minRight = 148;
    if (typeof grid.right === "string" && grid.right.includes("%")) {
      grid.right = minRight;
    } else if (rightNum == null || rightNum < minRight) {
      grid.right = minRight;
    }
  }

  const bottomNum =
    typeof grid.bottom === "number"
      ? grid.bottom
      : typeof grid.bottom === "string" &&
          /^\d+(\.\d+)?$/.test(grid.bottom.trim())
        ? Number(grid.bottom)
        : null;
  if (legendAtBottom) {
    if (bottomNum == null || bottomNum < 32) {
      if (typeof grid.bottom !== "string" || !grid.bottom.includes("%")) {
        grid.bottom = 36;
      }
    }
  } else if (bottomNum != null && bottomNum > 36 && !next.dataZoom) {
    if (typeof grid.bottom === "string" && grid.bottom.includes("%")) {
      grid.bottom = 16;
    } else {
      grid.bottom = 12;
    }
  } else if (
    typeof grid.bottom === "string" &&
    grid.bottom.includes("%") &&
    !next.dataZoom
  ) {
    grid.bottom = 16;
  } else if (
    next.dataZoom &&
    typeof grid.bottom === "string" &&
    grid.bottom.includes("%")
  ) {
    grid.bottom = Math.max(bottomNum || 0, 48);
  }
  next.grid = grid;
  return next;
}

const CARTESIAN_CHART_TYPES = new Set([
  "line",
  "bar",
  "scatter",
  "effectScatter",
  "heatmap",
  "candlestick",
  "boxplot",
  "parallel",
  "custom",
]);

export function needsCartesianAxis(option) {
  if (!option || typeof option !== "object") return false;
  if (option.xAxis || option.yAxis) return true;
  const series = option.series || [];
  const list = Array.isArray(series) ? series : [series];
  return list.some(
    (item) =>
      item &&
      typeof item === "object" &&
      CARTESIAN_CHART_TYPES.has(item.type),
  );
}

function buildThemeConfig(isDark, needsAxis) {
  const colors = themeColors(isDark);
  const base = {
    backgroundColor: "transparent",
    textStyle: { color: colors.text },
    title: {
      textStyle: { color: colors.text },
      subtextStyle: { color: colors.muted },
    },
    tooltip: {
      backgroundColor: colors.tooltipBg,
      borderColor: colors.tooltipBorder,
      textStyle: { color: colors.text },
    },
    legend: { ...AI_LEGEND_LAYOUT, textStyle: { color: colors.muted } },
  };
  if (!needsAxis) return base;
  const axis = {
    axisLine: { lineStyle: { color: colors.line } },
    axisLabel: { color: colors.muted },
    splitLine: { lineStyle: { color: colors.split } },
  };
  return {
    ...base,
    xAxis: axis,
    yAxis: axis,
    grid: { borderColor: colors.line },
  };
}

function isValidSeries(series) {
  return (
    series &&
    typeof series === "object" &&
    typeof series.type === "string" &&
    series.type.length > 0
  );
}

// Returns { option } on success or { error } with an i18n-friendly code.
export function parseEChartsOption(source, isDark = false) {
  if (typeof source !== "string" || !source.trim()) {
    return { option: null, error: "empty" };
  }
  let parsed;
  try {
    const cleaned = validateAndCleanJSON(source);
    if (!cleaned) return { option: null, error: "invalid-json" };
    parsed = JSON.parse(cleaned);
  } catch {
    return { option: null, error: "invalid-json" };
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    return { option: null, error: "invalid-option" };
  }

  if (!parsed.series) return { option: null, error: "missing-series" };
  if (Array.isArray(parsed.series)) {
    const series = parsed.series.filter(isValidSeries);
    if (series.length === 0) return { option: null, error: "missing-series" };
    parsed = { ...parsed, series };
  } else if (!isValidSeries(parsed.series)) {
    return { option: null, error: "missing-series" };
  }

  const themeConfig = buildThemeConfig(isDark, needsCartesianAxis(parsed));
  const option = normalizeAiChartLayout(mergeAiChartOption(themeConfig, parsed));
  return { option, error: null };
}
