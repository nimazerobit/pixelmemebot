from telegram import Update
from telegram.ext import ContextTypes
from telegram.error import Forbidden

import time
import jdatetime
from datetime import datetime
import pytz

from container import user_service
from core.config_loader import CFG, TEXTS
from core.check_user_join import check_required_chats

### --- Humanize time --- ###
def human_ago(seconds: int) -> str:
    if seconds < 60:
        return f"{seconds} ثانیه"
    minutes = seconds // 60
    if minutes < 60:
        return f"{minutes} دقیقه"
    hours = minutes // 60
    if hours < 24:
        return f"{hours} ساعت"
    days = hours // 24
    if days < 30:
        return f"{days} روز"
    months = days // 30
    if months < 12:
        return f"{months} ماه"
    years = months // 12
    return f"{years} سال"

### --- Return current timestamp --- ###
def now_ts() -> int:
    return int(time.time())

### --- Return current time string --- ###
def fmt_ts(ts: int) -> str:
    dt_tehran = datetime.fromtimestamp(ts, tz=pytz.UTC).astimezone(pytz.timezone("Asia/Tehran"))
    j_dt = jdatetime.datetime.fromgregorian(datetime=dt_tehran)
    return to_persian_digits(
        f"{j_dt.year:04d}-{j_dt.month:02d}-{j_dt.day:02d} "
        f"{j_dt.hour:02d}:{j_dt.minute:02d}:{j_dt.second:02d}"
    )

# persian digit map
PERSIAN_DIGIT_MAP = {
    "0": "۰", "1": "۱", "2": "۲", "3": "۳", "4": "۴",
    "5": "۵", "6": "۶", "7": "۷", "8": "۸", "9": "۹"
}

### --- Return persian digit --- ###
def to_persian_digits(text: str) -> str:
    return "".join(PERSIAN_DIGIT_MAP.get(ch, ch) for ch in str(text))

### --- Return current shamsi datetime --- ###
def get_persian_datetime_text(timestamp: int = None, prefix: str = "") -> str:
    tehran_tz = pytz.timezone("Asia/Tehran")
    if timestamp is None:
        now_tehran = datetime.now(tehran_tz)
        prefix = "🗓 امروز "
    else:
        now_tehran = datetime.fromtimestamp(timestamp, tehran_tz)
        prefix = prefix or ""
    j_now = jdatetime.datetime.fromgregorian(datetime=now_tehran)
    weekday_map = {
        0: "شنبه",
        1: "یکشنبه",
        2: "دوشنبه",
        3: "سه‌شنبه",
        4: "چهارشنبه",
        5: "پنجشنبه",
        6: "جمعه",
    }
    weekday = weekday_map[j_now.weekday()]
    date_str = f"{j_now.year}/{j_now.month:02d}/{j_now.day:02d}"
    time_str = now_tehran.strftime("%H:%M")
    return to_persian_digits(
        f"{prefix}{weekday}، تاریخ {date_str}، ساعت {time_str}"
    )

### --- Check is user content manager or not --- ###
async def is_content_manager(user_id: int) -> bool:
    user = await user_service.get_user(user_id)
    if user and user.banned:
        return False
    return user_id in set(CFG.get("CONTENT_MANAGER", []) + CFG.get("ADMINS", []) + CFG.get("OWNERS", []))

### --- Check is user admin or not --- ###
async def is_admin(user_id: int) -> bool:
    user = await user_service.get_user(user_id)
    if user and user.banned:
        return False
    return user_id in set(CFG.get("ADMINS", []) + CFG.get("OWNERS", []))

### --- Check is user owner or not --- ###
def is_owner(user_id: int) -> bool:
    return user_id in set(CFG.get("OWNERS", []))

### --- create user --- ###
async def ensure_user(update: Update, context: ContextTypes.DEFAULT_TYPE) -> bool:
    user = update.effective_user
    if user is None:
        return False
    try:
        existing_user = await user_service.get_user(user.id)
        if existing_user is None and CFG.get("NOTIFY_NEW_USER", False):
            for owner_id in CFG["OWNERS"]:
                await context.bot.send_message(
                    chat_id=owner_id,
                    text=TEXTS["admin"]["notify_new_user"].format(
                        user_id=user.id,
                        full_name=user.full_name,
                        username=f"@{user.username}" if user.username else "N/A"
                    ),
                    parse_mode="HTML"
                )
        await user_service.register_user(user.id, user.full_name)
        return True
    except Exception:
        return False

### --- Check is user banned or not --- ###
async def ban_guard(update: Update) -> bool:
    user = update.effective_user
    if not user:
        return True
    user_db = await user_service.get_user(user.id)
    if user_db and user_db.banned:
        if update.callback_query:
            await update.callback_query.answer(TEXTS["errors"]["banned"])
        else:
            await update.effective_chat.send_message(TEXTS["errors"]["banned"], parse_mode="HTML")
        return True
    return False

async def check_user(update: Update, context: ContextTypes.DEFAULT_TYPE, check_force_join: bool=True, check_ban: bool=True, check_user_db: bool=True):
    if check_user_db:
        await ensure_user(update, context)
    if check_ban:
        if await ban_guard(update):
            return False
    if check_force_join and not await is_admin(update.effective_user.id):
        if not await check_required_chats(update, context):
            return False
    return True

### --- Check is user has active chat with bot --- ###
async def has_active_private_chat(bot, user_id: int) -> bool:
    try:
        await bot.send_chat_action(chat_id=user_id, action="typing")
        return True
    except Forbidden:
        return False
    except Exception as e:
        return False