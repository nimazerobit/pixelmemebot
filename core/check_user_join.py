from telegram import Update, InlineKeyboardButton, InlineKeyboardMarkup
from telegram.ext import ContextTypes
from telegram.error import Forbidden, BadRequest

from core.config_loader import CFG, TEXTS

reported_missing_chats = set()

async def is_user_joined(bot, chat_id, user_id):
    try:
        member = await bot.get_chat_member(chat_id, user_id)
        return member.status in ["member", "administrator", "creator"]
    except Forbidden:
        return False
    except BadRequest:
        return False

async def check_required_chats(
    update: Update,
    context: ContextTypes.DEFAULT_TYPE,
    send_message: bool = True,
):
    user_id = update.effective_user.id
    not_joined_user = []

    for item in CFG.get("REQUIRED_CHATS", []):
        title = item["title"]
        join_link = item["join_link"]
        chat_id = item["chat_id"]

        try:
            bot_member = await context.bot.get_chat_member(chat_id, context.bot.id)
            if bot_member.status in ["left", "kicked"]:
                if chat_id not in reported_missing_chats:
                    for admin_id in CFG["OWNERS"]:
                        await context.bot.send_message(
                            admin_id,
                            text=TEXTS["required_chat"]["bot_not_joined"].format(
                                chat_id=chat_id,
                                title=title,
                            ),
                        )
                    reported_missing_chats.add(chat_id)
                continue
        except BadRequest:
            if chat_id not in reported_missing_chats:
                for admin_id in CFG["OWNERS"]:
                    await context.bot.send_message(
                        admin_id,
                        text=TEXTS["required_chat"]["bot_no_access"].format(
                            chat_id=chat_id,
                            title=title,
                        ),
                    )
                reported_missing_chats.add(chat_id)
            continue

        if not await is_user_joined(context.bot, chat_id, user_id):
            not_joined_user.append((title, join_link))

    if not_joined_user:
        if send_message:
            buttons = [
                [InlineKeyboardButton(title, url=join_link)]
                for title, join_link in not_joined_user
            ]
            buttons.append(
                [InlineKeyboardButton(TEXTS["required_chat"]["check_join_button"], callback_data="check_join_status")]
            )
            reply_markup = InlineKeyboardMarkup(buttons)

            text = TEXTS["required_chat"]["message"]
            
            if update.callback_query:
                await update.callback_query.edit_message_text(
                    text,
                    reply_markup=reply_markup,
                )
            else:
                await update.effective_message.reply_text(
                    text,
                    reply_markup=reply_markup,
                )
        return False

    return True

async def check_join_status_callback(update: Update, context: ContextTypes.DEFAULT_TYPE):
    query = update.callback_query
    data = query.data or ""

    # Check join status manual button
    if data == "check_join_status":
        if await check_required_chats(update, context, send_message=False):
            await query.answer(TEXTS["required_chat"]["join_verified"], show_alert=True)
            from core.main_menu_handler import MainMenu
            main_menu = MainMenu()
            await main_menu.show(update, context)
        else:
            await query.answer(TEXTS["required_chat"]["join_not_verified"], show_alert=True)
        return