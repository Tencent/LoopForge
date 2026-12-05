#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
multi_search.py — Tìm kiếm tổng hợp đa công cụ tìm kiếm (không phụ thuộc thư viện bên thứ ba)

Dùng kèm kỹ năng multi-search-engine. Chỉ phụ thuộc thư viện chuẩn Python 3.7+.

Hai chế độ:
  1. Chế độ liên kết (mặc định, không gửi yêu cầu mạng): tạo liên kết tìm kiếm có thể nhấp cho các công cụ đã chọn, dùng được trong mọi môi trường.
  2. Chế độ thu thập (--fetch): gửi yêu cầu tới trang tìm kiếm công khai với danh nghĩa trình duyệt, cố gắng trích xuất tiêu đề và liên kết,
     khử trùng lặp liên công cụ rồi xuất báo cáo Markdown / JSON. Một công cụ lỗi không ảnh hưởng các công cụ khác.

An toàn và tuân thủ:
  - Chỉ truy cập trang kết quả công khai của công cụ tìm kiếm, không cần API Key;
  - Cookie chỉ lưu tạm trong bộ nhớ trong một lượt tìm kiếm của từng công cụ (khi gặp 403/429 sẽ truy cập trang chủ để thiết lập phiên rồi
    thử lại một lần), không đọc/ghi đĩa, hủy ngay khi kết thúc phiên, không mô phỏng đăng nhập;
  - Gửi yêu cầu tuần tự, khoảng cách mặc định 1.5 giây, mỗi công cụ thử lại tối đa 1 lần, không vượt qua CAPTCHA;
  - Mặc định không ghi tệp, chỉ lưu báo cáo khi truyền tường minh --output.

Ví dụ (Windows dùng python, macOS/Linux có thể dùng python3):
  python multi_search.py --list-engines
  python multi_search.py "Hướng dẫn Python"
  python multi_search.py "react hooks" -e bing-cn,baidu --fetch
  python multi_search.py "Tin tức AI" --cn --time d --json
  python multi_search.py "site:github.com transformer" -e google --fetch
"""

import argparse
import base64
import datetime as _dt
import gzip
import http.cookiejar
import html as _html
import io
import json
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from html.parser import HTMLParser

# Xuất UTF-8 cho console Windows (Python 3.7+)
try:
    sys.stdout.reconfigure(encoding="utf-8")
except Exception:
    pass

USER_AGENT = (
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

# Tham số theo dõi: loại bỏ khi khử trùng lặp để tránh nhận diện cùng một trang thành các kết quả khác nhau
TRACKING_PARAMS = {
    "utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content",
    "fbclid", "gclid", "spm", "from", "isappinstalled", "ie", "f",
    "rsv_bp", "rsv_sug3", "oq",
}

# Bảng đăng ký công cụ tìm kiếm: phương thức thu thập đã được kiểm tra tính khả dụng năm 2026
# access: direct=kết nối trực tiếp từ Trung Quốc đại lục  intl=cần môi trường mạng quốc tế
# antibot: low/med/high biểu thị mức độ thân thiện của trang kết quả công khai với việc thu thập ngoài trình duyệt
ENGINES = {
    # ---------- Trong nước 7 ----------
    "bing-cn": {
        "name": "必应中国", "group": "cn", "access": "direct", "antibot": "low",
        "best": "综合网页、英文资料国内直出，抓取成功率最高，默认首选",
        "url": "https://cn.bing.com/search?q={q}&ensearch=0",
    },
    "bing-int": {
        "name": "必应国际版(国内入口)", "group": "cn", "access": "direct", "antibot": "low",
        "best": "在大陆直连获取国际结果，无需国际网络",
        "url": "https://cn.bing.com/search?q={q}&ensearch=1",
    },
    "baidu": {
        "name": "百度", "group": "cn", "access": "direct", "antibot": "high",
        "best": "中文资讯、百家号、贴吧、国内长尾信息",
        "url": "https://www.baidu.com/s?wd={q}&rn=10",
    },
    "so360": {
        "name": "360搜索", "group": "cn", "access": "direct", "antibot": "med",
        "best": "中文资讯、问答内容交叉验证",
        "url": "https://www.so.com/s?q={q}",
    },
    "sogou": {
        "name": "搜狗", "group": "cn", "access": "direct", "antibot": "med",
        "best": "微信/知乎内容收录、微信公众号文章(配合 weixin 引擎)",
        "url": "https://www.sogou.com/web?query={q}",
    },
    "weixin": {
        "name": "微信搜索", "group": "cn", "access": "direct", "antibot": "high",
        "best": "微信公众号文章，频繁请求会出现验证码",
        "url": "https://weixin.sogou.com/weixin?type=2&query={q}",
    },
    "shenma": {
        "name": "神马搜索", "group": "cn", "access": "direct", "antibot": "med",
        "best": "移动视角的中文长尾内容(UC/阿里系)",
        "url": "https://m.sm.cn/s?q={q}",
    },
    # ---------- Quốc tế 9 ----------
    "duckduckgo": {
        "name": "DuckDuckGo", "group": "global", "access": "intl", "antibot": "low",
        "best": "隐私无追踪、无埋点，html/lite 无 JS 端点结构稳定，国际环境首选",
        "url": "https://html.duckduckgo.com/html/?q={q}",
        "fetch": {"method": "POST", "post_url": "https://html.duckduckgo.com/html/",
                  "fallback": "https://lite.duckduckgo.com/lite/?q={q}"},
    },
    "google": {
        "name": "Google", "group": "global", "access": "intl", "antibot": "med",
        "best": "英文技术资料、官方文档、学术资源覆盖面最广",
        "url": "https://www.google.com/search?q={q}",
        "fetch_url": "https://www.google.com/search?q={q}&gbv=1&num=10",
    },
    "google-hk": {
        "name": "Google香港", "group": "global", "access": "intl", "antibot": "med",
        "best": "Google 备用入口，中文结果权重略高",
        "url": "https://www.google.com.hk/search?q={q}",
        "fetch_url": "https://www.google.com.hk/search?q={q}&gbv=1&num=10",
    },
    "ecosia": {
        "name": "Ecosia", "group": "global", "access": "intl", "antibot": "low",
        "best": "基于 Bing 索引，反爬宽松，Google 不可用时的国际平替",
        "url": "https://www.ecosia.org/search?q={q}",
    },
    "yahoo": {
        "name": "Yahoo", "group": "global", "access": "intl", "antibot": "med",
        "best": "英文/日文资讯、老站收录",
        "url": "https://search.yahoo.com/search?p={q}",
    },
    "startpage": {
        "name": "Startpage", "group": "global", "access": "intl", "antibot": "high",
        "best": "Google 结果源 + 隐私保护，抓取常被拦截",
        "url": "https://www.startpage.com/sp/search?query={q}",
    },
    "brave": {
        "name": "Brave", "group": "global", "access": "intl", "antibot": "high",
        "best": "独立索引、技术社区内容，需完整浏览器指纹，脚本成功率低",
        "url": "https://search.brave.com/search?q={q}",
    },
    "qwant": {
        "name": "Qwant", "group": "global", "access": "intl", "antibot": "high",
        "best": "欧盟隐私引擎，脚本成功率低，建议浏览器使用",
        "url": "https://www.qwant.com/?q={q}",
    },
    "wolframalpha": {
        "name": "WolframAlpha", "group": "global", "access": "intl", "antibot": "med",
        "best": "数学计算、单位换算、汇率、日期等结构化知识(非网页检索)",
        "url": "https://www.wolframalpha.com/input?i={q}",
        "extract": False,
    },
}

# Trang chuyên ngành (mục "điểm cộng" thứ 17+, không tính vào cam kết 16 công cụ, phù hợp tìm kiếm có định hướng)
VERTICAL_ENGINES = {
    "github": ("GitHub", "https://github.com/search?q={q}&type=repositories"),
    "stackoverflow": ("Stack Overflow", "https://stackoverflow.com/search?q={q}"),
    "zhihu": ("知乎", "https://www.zhihu.com/search?type=content&q={q}"),
    "bilibili": ("哔哩哔哩", "https://search.bilibili.com/all?keyword={q}"),
    "toutiao": ("今日头条", "https://so.toutiao.com/search?keyword={q}"),
    "juejin": ("掘金", "https://juejin.cn/search?query={q}"),
    "scholar": ("Google学术", "https://scholar.google.com/scholar?q={q}"),
    "baiduxs": ("百度学术", "https://xueshu.baidu.com/s?wd={q}"),
    "weibo": ("微博", "https://s.weibo.com/weibo?q={q}"),
}

# Bộ lọc thời gian hệ Google (tbs=qdr)
TIME_CODES = {"h": "qdr:h", "d": "qdr:d", "w": "qdr:w", "m": "qdr:m", "y": "qdr:y"}

CN_DEFAULT = ["bing-cn", "baidu", "sogou"]
GLOBAL_DEFAULT = ["duckduckgo", "google", "ecosia"]


def build_url(engine_id, query, time_code=None):
    'Tạo liên kết tìm kiếm theo mẫu của công cụ (dùng chung cho chế độ liên kết và chế độ thu thập).'
    if engine_id in ENGINES:
        tpl = ENGINES[engine_id]["url"]
    else:
        tpl = VERTICAL_ENGINES[engine_id][1]
    q = urllib.parse.quote(query, safe=":=")
    url = tpl.format(q=q)
    if time_code and engine_id in ("google", "google-hk"):
        url += "&tbs=" + TIME_CODES[time_code]
    elif time_code and engine_id == "sogou":
        url += "&tsn=" + {"d": "1", "w": "2", "m": "3", "y": "4"}[time_code]
    elif time_code and engine_id == "duckduckgo":
        url += "&df=" + time_code
    return url


# ------------------------- Thu thập và phân tích -------------------------

class _AnchorParser(HTMLParser):
    'Thu thập các thẻ <a href> và văn bản bên trong trên trang.'

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.anchors = []
        self._href = None
        self._text = []

    def handle_starttag(self, tag, attrs):
        if tag == "a":
            self._href = dict(attrs).get("href")
            self._text = []

    def handle_data(self, data):
        if self._href is not None:
            t = data.strip()
            if t:
                self._text.append(t)

    def handle_endtag(self, tag):
        if tag == "a" and self._href is not None:
            title = " ".join(self._text).strip()
            if title:
                self.anchors.append((self._href, title))
            self._href = None
            self._text = []


def _decode(body, headers):
    'Giải nén gzip + dò tìm bảng mã.'
    if headers.get("Content-Encoding", "") == "gzip":
        body = gzip.GzipFile(fileobj=io.BytesIO(body)).read()
    charset = headers.get_content_charset()
    for enc in (charset, "utf-8", "gb18030"):
        if not enc:
            continue
        try:
            return body.decode(enc)
        except (UnicodeDecodeError, LookupError):
            continue
    return body.decode("utf-8", errors="replace")


def new_session():
    'Tạo phiên Cookie trong bộ nhớ chỉ tồn tại cho một lần truy vấn công cụ tìm kiếm (không ghi xuống đĩa).'
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    return opener, jar


def http_get(url, timeout, opener=None):
    req = urllib.request.Request(url, headers={
        "User-Agent": USER_AGENT,
        "Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
        "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
        "Accept-Encoding": "gzip",
    })
    _open = opener.open if opener is not None else urllib.request.urlopen
    with _open(req, timeout=timeout) as resp:
        return resp.status, _decode(resp.read(), resp.headers), resp.geturl()


def http_post(url, data, timeout, opener=None):
    body = urllib.parse.urlencode(data).encode("utf-8")
    req = urllib.request.Request(url, data=body, headers={
        "User-Agent": USER_AGENT,
        "Content-Type": "application/x-www-form-urlencoded",
        "Accept": "text/html,application/xhtml+xml,*/*;q=0.8",
        "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
        "Accept-Encoding": "gzip",
        "Origin": "https://html.duckduckgo.com",
        "Referer": "https://html.duckduckgo.com/",
    })
    _open = opener.open if opener is not None else urllib.request.urlopen
    with _open(req, timeout=timeout) as resp:
        return resp.status, _decode(resp.read(), resp.headers), resp.geturl()


def unwrap_ddg(href):
    'Khôi phục duckduckgo.com/l/?uddg=<URL thực> về địa chỉ đích.'
    if "duckduckgo.com/l/" in href:
        qs = urllib.parse.urlparse(href).query
        uddg = urllib.parse.parse_qs(qs).get("uddg", [""])[0]
        if uddg:
            return uddg
    return href


def unwrap_bing(href):
    'Khôi phục liên kết chuyển hướng bing.com/ck/a?...&u=a1<base64url> về địa chỉ đích.'
    if "bing.com/ck/a" in href:
        u = urllib.parse.parse_qs(urllib.parse.urlparse(href).query).get("u", [""])[0]
        if u.startswith("a1"):
            raw = u[2:]
            raw += "=" * (-len(raw) % 4)
            try:
                return base64.urlsafe_b64decode(raw).decode("utf-8")
            except Exception:
                return href
    return href


def unwrap_yahoo(href):
    'Khôi phục RU=<URL thực> trong đoạn đường dẫn của liên kết chuyển hướng Yahoo r.search.yahoo.com.'
    if "r.search.yahoo.com/" in href and "/RU=" in href:
        tail = href.split("/RU=", 1)[1]
        target = tail.split("/", 1)[0]
        if target:
            return urllib.parse.unquote(target)
    return href


def unwrap_google(href):
    'Khôi phục chuyển hướng /url?q=<đích>&sa=... của Google phiên bản cơ bản.'
    if href.startswith("/url?") or href.startswith("https://www.google.com/url?") \
            or href.startswith("https://www.google.com.hk/url?"):
        qs = href.split("?", 1)[1]
        target = urllib.parse.parse_qs(qs).get("q", [""])[0]
        if target:
            return target
    return href


# Tên miền riêng của từng công cụ tìm kiếm + đường dẫn chuyển hướng kết quả được phép giữ lại
_OWN_HOSTS = {
    "bing-cn": {"cn.bing.com", "www.bing.com", "bing.com"},
    "bing-int": {"cn.bing.com", "www.bing.com", "bing.com"},
    "baidu": {"www.baidu.com", "baidu.com"},
    "so360": {"www.so.com", "so.com"},
    "sogou": {"www.sogou.com", "sogou.com"},
    "shenma": {"m.sm.cn", "sm.cn", "lmda.sm.cn"},
    "weixin": {"weixin.sogou.com", "www.sogou.com"},
    "duckduckgo": {"duckduckgo.com", "html.duckduckgo.com", "lite.duckduckgo.com"},
    "google": {"www.google.com", "google.com"},
    "google-hk": {"www.google.com.hk", "google.com.hk"},
    "ecosia": {"www.ecosia.org", "ecosia.org"},
    "yahoo": {"search.yahoo.com", "yahoo.com", "r.search.yahoo.com"},
    "startpage": {"www.startpage.com", "startpage.com"},
    "brave": {"search.brave.com", "brave.com"},
    "qwant": {"www.qwant.com", "qwant.com"},
}

# Các đường dẫn này thuộc tên miền nội bộ là "chuyển hướng kết quả" nên giữ lại; các liên kết nội bộ còn lại coi là điều hướng/trang chuyên mục và loại bỏ
_WRAPPER_PATHS = ("/link?", "/ck/a", "/url?", "/l/?", "/RU=", "/jump")


def is_internal_nav(engine_id, url):
    host = urllib.parse.urlparse(url).netloc.lower()
    if host not in _OWN_HOSTS.get(engine_id, set()):
        return False
    pathq = urllib.parse.urlparse(url).path + "?" + urllib.parse.urlparse(url).query
    return not any(w in pathq for w in _WRAPPER_PATHS)


def is_result_link(engine_id, href, title):
    if not href or len(title) < 6:
        return False
    href = href.strip()
    low = href.lower()
    if low.startswith(("javascript:", "#", "mailto:")):
        return False
    # Liên kết chuyển hướng của công cụ tìm kiếm được giữ lại tường minh
    if engine_id == "baidu" and "baidu.com/link?url=" in low:
        return True
    if engine_id in ("so360", "sogou", "shenma") and ("/link?" in low or "/jump" in low):
        return True
    if engine_id == "weixin" and "mp.weixin.qq.com" in low:
        return True
    if low.startswith("http"):
        host = urllib.parse.urlparse(href).netloc.lower()
        own_hosts = _OWN_HOSTS.get(engine_id, set())
        if host not in own_hosts:
            return True
        # Nội bộ trang nhưng thuộc liên kết chuyển hướng kết quả
        if "baidu.com/link?url=" in low or "bing.com/ck/a" in low:
            return True
    return False


def normalize_url(url):
    'Chuẩn hóa URL để loại bỏ trùng lặp.'
    try:
        p = urllib.parse.urlparse(url)
        host = p.netloc.lower().replace("www.", "")
        qs = [(k, v) for k, v in urllib.parse.parse_qsl(p.query)
              if k.lower() not in TRACKING_PARAMS]
        path = p.path.rstrip("/")
        query = urllib.parse.urlencode(sorted(qs))
        return urllib.parse.urlunparse((p.scheme.lower(), host, path, "", query, ""))
    except Exception:
        return url


# ------------------------- Trình phân tích riêng cho công cụ tìm kiếm -------------------------
# Cấu trúc khối kết quả của các công cụ tìm kiếm phổ biến khác nhau, trích xuất chính xác thẻ neo tiêu đề <h2>/<h3>,
# tránh nhận nhầm breadcrumb, tên miền <cite>, liên kết điều hướng thành kết quả.

def _clean_text(raw):
    text = re.sub(r"<[^>]+>", "", raw)
    text = _html.unescape(text)
    text = re.sub(r"\s+", " ", text).strip()
    # Loại bỏ phần hiển thị tên miền mà công cụ tìm kiếm nối vào cuối tiêu đề, như "Hướng dẫn — www.baidu.com"
    text = re.sub(r"\s+[—–\-|]\s*(?:https?://)?(?:[a-z0-9-]+\.)+[a-z]{2,}(?:[/?#]\S*)?$",
                  "", text, flags=re.I)
    return text.strip(" —–-|")


# Nhiễu tiêu đề không phải kết quả như tìm kiếm đề xuất/khối quảng cáo
_NOISE_TITLES = ("其他人还搜", "相关搜索", "进一步探索", "更多相关", "查看全部",
                 "大家还在搜", "为您推荐")

# Tên miền trung chuyển quảng cáo/theo dõi lượt nhấp (không phải trang nội dung thực)
_TRACKER_HOSTS = {"e.so.com", "p.baidu.com", "pos.baidu.com", "e.baidu.com"}


def is_noise(title, href):
    if any(n in title for n in _NOISE_TITLES):
        return True
    try:
        if urllib.parse.urlparse(href).netloc.lower() in _TRACKER_HOSTS:
            return True
    except Exception:
        return True
    return False


def _take(patterns, page, limit):
    'Trích xuất tuần tự theo một nhóm biểu thức chính quy (href_group, title_group), trả về ngay khi khớp.'
    out, seen = [], set()
    for pat in patterns:
        for m in re.finditer(pat, page, flags=re.S | re.I):
            href, title = m.group(1), _clean_text(m.group(2))
            if not href or len(title) < 4 or is_noise(title, href):
                continue
            key = normalize_url(href)
            if key in seen:
                continue
            seen.add(key)
            out.append({"title": title, "url": href})
            if len(out) >= limit:
                return out
        if out:
            return out
    return out


def extract_bing(page, limit):
    # <li class="b_algo"><h2><a href="liên kết thực hoặc chuyển hướng ck/a">Tiêu đề</a></h2>
    return _take([r'<h2[^>]*>\s*<a\b[^>]*?href="([^"]+)"[^>]*>(.*?)</a>'], page, limit)


def extract_h3_anchor(page, limit):
    """Baidu/360/Sogou/Yahoo: phân tích thẻ a đầu tiên bên trong h3.

    360 đặt địa chỉ thực trong thuộc tính data-mdurl, href là trung chuyển /link, ưu tiên lấy data-mdurl.
    """
    out, seen = [], set()
    for block in re.finditer(r"<h3[^>]*>(.*?)</h3>", page, flags=re.S | re.I):
        am = re.search(r"<a\b([^>]*)>(.*?)</a>", block.group(1), flags=re.S | re.I)
        if not am:
            continue
        attrs, inner = am.group(1), am.group(2)
        hm = re.search(r'href="([^"]+)"', attrs)
        if not hm:
            continue
        href = hm.group(1)
        md = re.search(r'data-mdurl="([^"]+)"', attrs)
        if md and md.group(1).startswith("http"):
            href = _html.unescape(md.group(1))
        title = _clean_text(inner)
        if len(title) < 4 or is_noise(title, href):
            continue
        key = normalize_url(href)
        if key in seen:
            continue
        seen.add(key)
        out.append({"title": title, "url": href})
        if len(out) >= limit:
            break
    return out


def extract_ddg(page, limit):
    out, seen = [], set()
    for m in re.finditer(r'<a\b([^>]*class="result__a"[^>]*)>(.*?)</a>', page, flags=re.S):
        attrs, inner = m.group(1), m.group(2)
        hm = re.search(r'href="([^"]+)"', attrs)
        if not hm:
            continue
        href, title = hm.group(1), _clean_text(inner)
        if len(title) < 4:
            continue
        key = normalize_url(href)
        if key in seen:
            continue
        seen.add(key)
        out.append({"title": title, "url": href})
        if len(out) >= limit:
            break
    return out


def extract_google(page, limit):
    # Phiên bản cơ bản: <a href="..."><h3>Tiêu đề</h3></a> (href có thể là chuyển hướng /url?q=)
    return _take([r'<a\b[^>]*?href="([^"]+)"[^>]*>(?:(?!</a>).)*?<h3[^>]*>(.*?)</h3>'],
                 page, limit)


def extract_weixin(page, limit):
    return _take([r'<a\b[^>]*?href="(https://mp\.weixin\.qq\.com/[^"]+)"[^>]*>(.*?)</a>'],
                 page, limit)


def extract_github(page, limit):
    # Liên kết kết quả tìm kiếm kho lưu trữ (cấu trúc search-title bản mới 2025+ / v-align-middle bản cũ)
    return _take([
        r'class="search-title[^"]*"[^>]*>\s*<a\b[^>]*?href="(/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)"[^>]*>(.*?)</a>',
        r'<a\b[^>]*?data-testid="results-list-item-title"[^>]*?href="(/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)"[^>]*>(.*?)</a>',
        r'<a\b[^>]*?class="v-align-middle"[^>]*?href="(/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)"[^>]*>(.*?)</a>',
    ], page, limit)


# Công cụ tìm kiếm → trình phân tích riêng; công cụ không được liệt kê sẽ lùi về quét thẻ neo toàn trang
_EXTRACTORS = {
    "bing-cn": extract_bing, "bing-int": extract_bing,
    "baidu": extract_h3_anchor, "so360": extract_h3_anchor,
    "sogou": extract_h3_anchor, "yahoo": extract_h3_anchor,
    "stackoverflow": extract_h3_anchor,
    "duckduckgo": extract_ddg,
    "google": extract_google, "google-hk": extract_google,
    "weixin": extract_weixin, "github": extract_github,
}


def extract_results(engine_id, page_html, limit):
    parser_fn = _EXTRACTORS.get(engine_id)
    if parser_fn is not None:
        raw = parser_fn(page_html, limit)
    else:
        parser = _AnchorParser()
        try:
            parser.feed(page_html)
        except Exception:
            pass
        raw = [{"title": t, "url": h} for h, t in parser.anchors
               if is_result_link(engine_id, h, t)][:limit]
    out, seen = [], set()
    for item in raw:
        href = item["url"].strip()
        if href.startswith("//"):
            href = "https:" + href
        elif href.startswith("/"):
            base = ENGINES[engine_id]["url"] if engine_id in ENGINES \
                else VERTICAL_ENGINES[engine_id][1]
            href = urllib.parse.urljoin(base, href)
        href = unwrap_yahoo(href)
        href = unwrap_ddg(href)
        href = unwrap_bing(href)
        href = unwrap_google(href)
        href = _html.unescape(href)
        title = _html.unescape(re.sub(r"\s+", " ", item["title"]))
        if is_noise(title, href) or is_internal_nav(engine_id, href):
            continue
        key = normalize_url(href)
        if key in seen:
            continue
        seen.add(key)
        out.append({"title": title, "url": href})
        if len(out) >= limit:
            break
    return out


# ------------------------- Đoạn trích DDG (cấu trúc ổn định, phân tích riêng) -------------------------

def extract_ddg_snippets(page_html):
    'Văn bản đoạn trích từ điểm cuối DuckDuckGo html, trả về theo thứ tự xuất hiện để bổ sung cho báo cáo.'
    return [_html.unescape(re.sub(r"<[^>]+>", "", s)).strip()
            for s in re.findall(r'class="result__snippet"[^>]*>(.*?)</a>',
                                page_html, flags=re.S)][:10]


# ------------------------- Thực thi công cụ tìm kiếm -------------------------

def _do_request(engine_id, fetch_tpl, post_cfg, query, q, args, opener):
    'Thực hiện một yêu cầu tìm kiếm bằng phiên đã cho, trả về HTML của trang.'
    url = fetch_tpl.format(q=q)
    if post_cfg and post_cfg.get("method") == "POST":
        data = {"q": query}
        if args.time:
            data["df"] = args.time
        try:
            _, page, _ = http_post(post_cfg["post_url"], data, args.timeout, opener)
        except Exception:
            _, page, _ = http_get(post_cfg["fallback"].format(q=q), args.timeout, opener)
        return page
    return http_get(url, args.timeout, opener)[1]


def search_one(engine_id, query, args):
    """Thu thập từ một công cụ tìm kiếm đơn lẻ, trả về (results, error).

    Quản lý phiên (khớp với luồng công việc gốc): mỗi công cụ dùng một CookieJar độc lập trong bộ nhớ;
    khi yêu cầu đầu tiên gặp 403/418/429/503, thực hiện GET trang chủ công cụ một lần trước để thiết lập phiên,
    đợi 2 giây rồi chỉ thử lại 1 lần. Cookie không ghi xuống đĩa và bị hủy ngay khi hàm trả về.
    """
    if engine_id in ENGINES:
        meta = ENGINES[engine_id]
        fetch_tpl = meta.get("fetch_url", meta["url"])
        post_cfg = meta.get("fetch")
        req_host_url = post_cfg["post_url"] if post_cfg else fetch_tpl
    else:  # Trang chuyên biệt
        meta, post_cfg = {"group": "vertical"}, None
        fetch_tpl = VERTICAL_ENGINES[engine_id][1]
        req_host_url = fetch_tpl
    q = urllib.parse.quote(query, safe=":=")
    if args.time and engine_id in ("google", "google-hk"):
        fetch_tpl += "&tbs=" + TIME_CODES[args.time]

    opener, _jar = new_session()
    try:
        page = _do_request(engine_id, fetch_tpl, post_cfg, query, q, args, opener)
    except urllib.error.HTTPError as e:
        if e.code not in (403, 418, 429, 503):
            return [], f"HTTP {e.code}"
        # Làm nóng phiên: truy cập trang chủ cùng trang để lấy Cookie phiên, thử lại sau 2 giây
        home = urllib.parse.urlparse(req_host_url)
        home_url = f"{home.scheme}://{home.netloc}/"
        try:
            http_get(home_url, args.timeout, opener)
            time.sleep(2)
            page = _do_request(engine_id, fetch_tpl, post_cfg, query, q, args, opener)
        except urllib.error.HTTPError as e2:
            return [], f"HTTP {e2.code}（会话预热后仍被拦截，建议换引擎或改用链接模式）"
        except (urllib.error.URLError, TimeoutError, OSError) as e2:
            return [], f"HTTP {e.code} 后会话预热失败（{type(e2).__name__}），建议换引擎"
    except (urllib.error.URLError, TimeoutError, OSError) as e:
        return [], f"网络不可达/超时（{type(e).__name__}；该引擎可能需国际网络）"

    low = page.lower()
    if any(k in low for k in ("captcha", "/sorry/", "验证", "人机校验")) and len(low) < 6000:
        return [], "出现验证码/人机校验，已按规范停止抓取"
    results = extract_results(engine_id, page, args.limit)
    if not results:
        return [], "页面已返回但未解析到结果（结构变化或地区重定向）"
    if engine_id == "duckduckgo":
        snippets = extract_ddg_snippets(page)
        for i, r in enumerate(results):
            if i < len(snippets):
                r["snippet"] = snippets[i]
    return results, None


def merge_results(per_engine):
    'Gộp và loại bỏ trùng lặp giữa các công cụ tìm kiếm, kết quả xuất hiện ở nhiều nguồn sẽ được xếp hạng cao hơn.'
    merged = {}
    order = []
    for engine_id, results in per_engine:
        for rank, r in enumerate(results):
            key = normalize_url(r["url"])
            if key not in merged:
                merged[key] = {
                    "title": r["title"], "url": r["url"],
                    "engines": [engine_id], "best_rank": rank,
                    "snippet": r.get("snippet", ""),
                }
                order.append(key)
            else:
                if engine_id not in merged[key]["engines"]:
                    merged[key]["engines"].append(engine_id)
                merged[key]["best_rank"] = min(merged[key]["best_rank"], rank)
                if not merged[key]["snippet"] and r.get("snippet"):
                    merged[key]["snippet"] = r["snippet"]
    items = [merged[k] for k in order]
    items.sort(key=lambda x: (-len(x["engines"]), x["best_rank"]))
    return items


# ------------------------- Đầu ra -------------------------

def engine_label(eid):
    if eid in ENGINES:
        return ENGINES[eid]["name"]
    return VERTICAL_ENGINES[eid][0]


def render_markdown(query, engine_ids, attempted, failures, merged, link_urls, fetched):
    now = _dt.datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    lines = ["# 多引擎搜索报告", "",
             f"- 查询词：`{query}`", f"- 生成时间：{now}",
             f"- 模式：{'抓取聚合' if fetched else '链接生成（未发起网络请求）'}"]
    ok = [f"{engine_label(e)}({e})" for e, ok_ in attempted if ok_]
    bad = [f"{engine_label(e)}({e}): {reason}" for e, reason in failures]
    lines.append(f"- 成功引擎：{', '.join(ok) if ok else '无'}")
    if bad:
        lines.append(f"- 失败引擎：{'; '.join(bad)}")
    lines.append("")
    if fetched:
        lines.append(f"## 去重后结果（共 {len(merged)} 条，多源命中优先）")
        for i, r in enumerate(merged, 1):
            host = urllib.parse.urlparse(r["url"]).netloc
            src = ", ".join(engine_label(e) for e in r["engines"])
            lines.append(f"{i}. **{r['title']} — {host}**")
            lines.append(f"   - 链接：{r['url']}")
            lines.append(f"   - 来源：{src}")
            if r.get("snippet"):
                lines.append(f"   - 摘要：{r['snippet'][:200]}")
        lines.append("")
    lines.append("## 各引擎搜索链接（点击即可在浏览器查看完整结果）")
    lines.append("| 引擎 | 链接 |")
    lines.append("|---|---|")
    for eid in engine_ids:
        lines.append(f"| {engine_label(eid)} | {link_urls[eid]} |")
    lines.append("")
    return "\n".join(lines)


def render_json(query, attempted, failures, merged, link_urls, fetched):
    return {
        "query": query,
        "mode": "fetch" if fetched else "links",
        "searched_at": _dt.datetime.now().isoformat(timespec="seconds"),
        "engines_ok": [e for e, ok_ in attempted if ok_],
        "engines_failed": [{"engine": e, "reason": why} for e, why in failures],
        "result_count": len(merged),
        "results": [
            {"rank": i, "title": r["title"], "url": r["url"],
             "engines": r["engines"], "snippet": r.get("snippet", "")}
            for i, r in enumerate(merged, 1)
        ],
        "search_links": link_urls,
    }


# ------------------------- CLI -------------------------

def resolve_engine_ids(args):
    all_cn = [e for e, m in ENGINES.items() if m["group"] == "cn"]
    all_global = [e for e, m in ENGINES.items() if m["group"] == "global"]
    if args.all:
        engine_ids = list(ENGINES.keys())
    elif args.cn:
        engine_ids = all_cn
    elif args.global_:
        engine_ids = all_global
    elif args.engines:
        engine_ids = [e.strip() for e in args.engines.split(",") if e.strip()]
    else:
        engine_ids = CN_DEFAULT
    if args.vertical:
        engine_ids += [v.strip() for v in args.vertical.split(",") if v.strip()]
    unknown = [e for e in engine_ids if e not in ENGINES and e not in VERTICAL_ENGINES]
    if unknown:
        sys.exit(f"未知引擎: {', '.join(unknown)}；用 --list-engines 查看全部引擎")
    # Chế độ liên kết cho phép wolframalpha; chế độ thu thập không hỗ trợ phân tích kết quả cho trang này
    return engine_ids


def main(argv=None):
    parser = argparse.ArgumentParser(
        description='Tìm kiếm tổng hợp đa công cụ (không phụ thuộc ngoài, hỗ trợ chế độ liên kết và chế độ thu thập)')
    parser.add_argument("query", nargs="?", help='Từ khóa tìm kiếm (hỗ trợ toán tử như site:/filetype:)')
    parser.add_argument("-e", "--engines", help='ID công cụ tìm kiếm phân cách bằng dấu phẩy, ví dụ: bing-cn,baidu,duckduckgo')
    parser.add_argument("--cn", action="store_true", help='Sử dụng tất cả 7 công cụ nội địa')
    parser.add_argument("--global", dest="global_", action="store_true", help='Sử dụng tất cả 9 công cụ quốc tế')
    parser.add_argument("--all", action="store_true", help='Sử dụng tất cả 16 công cụ')
    parser.add_argument("--vertical", help='Thêm trang chuyên biệt: github,zhihu,bilibili,scholar, v.v.')
    parser.add_argument("--time", choices=list(TIME_CODES), help='Phạm vi thời gian h/d/w/m/y (áp dụng cho google/sogou/ddg)')
    parser.add_argument("--fetch", action="store_true", help='Thu thập trang kết quả tìm kiếm và trích xuất dữ liệu (mặc định chỉ tạo liên kết)')
    parser.add_argument("--limit", type=int, default=8, help='Số kết quả trích xuất tối đa cho mỗi công cụ, mặc định 8')
    parser.add_argument("--delay", type=float, default=1.5, help='Khoảng cách giữa các yêu cầu thu thập (giây), mặc định 1.5')
    parser.add_argument("--timeout", type=float, default=10.0, help='Thời gian chờ tối đa cho mỗi yêu cầu (giây), mặc định 10')
    parser.add_argument("--json", action="store_true", help='Xuất định dạng JSON thay vì Markdown')
    parser.add_argument("--output", help='Lưu báo cáo vào tệp chỉ định (mặc định chỉ in ra đầu ra chuẩn)')
    parser.add_argument("--list-engines", action="store_true", help='Liệt kê tất cả công cụ tìm kiếm rồi thoát')
    args = parser.parse_args(argv)

    if args.list_engines:
        print('== 16 công cụ tìm kiếm cốt lõi ==')
        for eid, m in ENGINES.items():
            tag = "国内" if m["group"] == "cn" else "国际"
            net = "大陆直连" if m["access"] == "direct" else "需国际网络"
            print(f"  {eid:13s} [{tag}|{net}|反爬{m['antibot']}] {m['name']}：{m['best']}")
        print('\n== Trang chuyên biệt (thêm qua --vertical) ==')
        for eid, (name, _) in VERTICAL_ENGINES.items():
            print(f"  {eid:13s} {name}")
        print("\n默认国内组合：" + ",".join(CN_DEFAULT))
        print("默认国际组合：" + ",".join(GLOBAL_DEFAULT))
        return 0

    if not args.query or not args.query.strip():
        parser.error("查询词为空（仅空格也视为空），请提供有效关键词")
    if args.limit < 1:
        parser.error("--limit 必须为正整数（1-50），当前为 %s" % args.limit)
    if args.timeout <= 0:
        parser.error("--timeout 必须大于 0（秒），当前为 %s" % args.timeout)
    if args.delay < 0:
        parser.error("--delay 不能为负数，当前为 %s" % args.delay)
    if len(urllib.parse.quote(args.query, safe="")) > 1800:
        print('Gợi ý: Từ khóa truy vấn sau khi mã hóa vượt quá 1800 ký tự, công cụ tìm kiếm có thể cắt bớt, nên chia thành nhiều lần tìm kiếm',
              file=sys.stderr)

    engine_ids = resolve_engine_ids(args)
    link_urls = {eid: build_url(eid, args.query, args.time) for eid in engine_ids}

    attempted, failures, per_engine = [], [], []
    merged = []
    if args.fetch:
        for i, eid in enumerate(engine_ids):
            if ENGINES.get(eid, {}).get("extract", True) is False:
                failures.append((eid, "该引擎为计算型知识入口，不适用网页结果解析，请直接点击链接"))
                attempted.append((eid, False))
                continue
            results, err = search_one(eid, args.query, args)
            if err:
                failures.append((eid, err))
                attempted.append((eid, False))
            else:
                attempted.append((eid, True))
                per_engine.append((eid, results))
            if i < len(engine_ids) - 1:
                time.sleep(max(args.delay, 1.0))
        merged = merge_results(per_engine)

    if args.json:
        report = json.dumps(render_json(args.query, attempted, failures, merged,
                                        link_urls, args.fetch), ensure_ascii=False, indent=2)
    else:
        report = render_markdown(args.query, engine_ids, attempted, failures, merged,
                                 link_urls, args.fetch)
    if args.output:
        try:
            with open(args.output, "w", encoding="utf-8") as f:
                f.write(report)
        except OSError as exc:
            sys.exit(f"无法写入输出文件 {args.output}：{exc}（请检查目录是否存在、是否有写权限）")
        print(f"报告已保存：{args.output}", file=sys.stderr)
    else:
        print(report)
    return 0 if (not args.fetch or not failures or merged) else 1


if __name__ == "__main__":
    sys.exit(main())
