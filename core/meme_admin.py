from telegram import Update, InlineKeyboardButton, InlineKeyboardMarkup
from telegram.ext import ContextTypes
from container import meme_service
from models.meme import Meme
from core.config_loader import TEXTS
from core.utils import is_admin, is_content_manager, check_user, fmt_ts

def _build_admin_info_text(meme: Meme) -> str:
    title = meme.title or "بدون عنوان"
    tags = meme.tags or "بدون تگ"
    return TEXTS["meme"]["meme_admin"]["info"].format(
        uuid=meme.uuid,
        title=title,
        tags=", ".join(tags) if isinstance(tags, list) else tags,
        file_id=meme.file_id,
        type=meme.type or "unknown",
        publisher_id=meme.publisher_user_id,
        created_at=fmt_ts(meme.created_at)
    )

def _build_admin_action_keyboard(meme: Meme) -> InlineKeyboardMarkup:
    keyboard = [
        [
            InlineKeyboardButton(TEXTS["meme"]["meme_admin"]["buttons"]["remove"], callback_data=f"ma:delete:{meme.uuid}:{meme.publisher_user_id}"),
            InlineKeyboardButton(
                f"{TEXTS['meme']['meme_admin']['buttons']['unban'] if meme.is_banned else TEXTS['meme']['meme_admin']['buttons']['ban']}", 
                callback_data=f"ma:ban:{meme.uuid}:{meme.publisher_user_id}"
            ),
        ],
        [
            InlineKeyboardButton(TEXTS["meme"]["meme_admin"]["buttons"]["edit_title"], callback_data=f"ma:edit_title:{meme.uuid}:{meme.publisher_user_id}"),
            InlineKeyboardButton(TEXTS["meme"]["meme_admin"]["buttons"]["edit_tags"], callback_data=f"ma:edit_tags:{meme.uuid}:{meme.publisher_user_id}"),
        ],
        [
            InlineKeyboardButton(
                f"{TEXTS['meme']['meme_admin']['buttons']['already_verified'] if meme.is_verified else TEXTS['meme']['meme_admin']['buttons']['verify']}"
            , callback_data=f"ma:verify:{meme.uuid}:{meme.publisher_user_id}")
        ],
        [
            InlineKeyboardButton(TEXTS["meme"]["meme_admin"]["buttons"]["refresh"], callback_data=f"ma:refresh:{meme.uuid}:{meme.publisher_user_id}"),
        ]
    ]
    return InlineKeyboardMarkup(keyboard)

async def _refresh_review_message(context: ContextTypes.DEFAULT_TYPE, meme, title: str | None = None, tags: list[str] | None = None):
    if not (meme.review_chat_id and meme.review_message_id):
        return
    try:
        chat_info = await context.bot.get_chat(meme.publisher_user_id)
        publisher_fullname = chat_info.full_name
        caption_text = TEXTS["meme"]["content_manager_caption"].format(
            title=title if title is not None else meme.title,
            tags=", ".join(tags if tags is not None else (meme.tags or [])),
            publisher=f"{publisher_fullname} ({meme.publisher_user_id})"
        )
        admin_keyboard = InlineKeyboardMarkup([[
            InlineKeyboardButton(TEXTS["meme"]["button"]["approve_admin"], callback_data=f"admin_vote:approve:{meme.uuid}", api_kwargs={"style": "success"}),
            InlineKeyboardButton(TEXTS["meme"]["button"]["reject_admin"], callback_data=f"admin_vote:reject:{meme.uuid}", api_kwargs={"style": "danger"}),
        ]])
        await context.bot.edit_message_caption(
            chat_id=meme.review_chat_id,
            message_id=meme.review_message_id,
            caption=caption_text,
            reply_markup=admin_keyboard,
            parse_mode="HTML"
        )
    except Exception:
        pass


async def get_meme(update: Update, context: ContextTypes.DEFAULT_TYPE, uuid: str | None = None):
    if not await check_user(update, context):
        return
    user = update.effective_user
    message = update.effective_message
    query = update.callback_query
    # permission check
    if not await is_content_manager(user.id):
        return
    # resolve meme uuid
    if not uuid:
        if not message or not message.reply_to_message:
            await message.reply_text(TEXTS["errors"]["reply_only"])
            return
        replied = message.reply_to_message
        file_id = None
        if replied.video:
            file_id = replied.video.file_id
        elif replied.voice:
            file_id = replied.voice.file_id
        if not file_id:
            await message.reply_text(TEXTS["meme"]["meme_admin"]["errors"]["file_id"])
            return
        meme = await meme_service.get_meme_by_file_id(file_id)
        if not meme:
            await message.reply_text(TEXTS["meme"]["meme_admin"]["errors"]["meme_not_found"])
            return
        uuid = meme.uuid
    # load meme info
    meme = await meme_service.get_meme_full_details(uuid)
    if not meme:
        await message.reply_text(TEXTS["meme"]["meme_admin"]["errors"]["meme_not_found"])
        return
    keyboard = _build_admin_action_keyboard(meme)
    info_text = _build_admin_info_text(meme)
    # send edit message
    if query:
        await query.edit_message_text(info_text, parse_mode="HTML", reply_markup=keyboard)
    else:
        await message.reply_text(info_text, parse_mode="HTML", reply_markup=keyboard)

async def meme_admin_callbacks(update: Update, context: ContextTypes.DEFAULT_TYPE):
    if not await check_user(update, context, check_force_join=False):
        return
    
    query = update.callback_query
    data = query.data or ""
    user_id = update.effective_user.id
    
    if not await is_admin(user_id):
        await query.answer(TEXTS["errors"]["access_denied"], show_alert=True)
        return
    
    if data.startswith("ma:"):
        _, action, uuid, sender_id = data.split(":", 3)
        sender_id = int(sender_id)
        
        if user_id != sender_id:
            await query.answer(TEXTS["errors"]["access_denied"], show_alert=True)
            return
            
        meme = await meme_service.get_meme_full_details(uuid)
        if not meme:
            await query.answer(TEXTS["errors"]["not_found"], show_alert=True)
            return

        if action == "delete":
            if meme.review_chat_id and meme.review_message_id:
                try:
                    await context.bot.delete_message(chat_id=meme.review_chat_id, message_id=meme.review_message_id)
                except Exception:
                    pass
            if await meme_service.delete_meme(uuid):
                await query.answer(TEXTS["meme"]["meme_admin"]["alert"]["remove_success"], show_alert=True)
            else:
                await query.answer(TEXTS["meme"]["meme_admin"]["alert"]["remove_failed"], show_alert=True)
            try:
                await context.bot.delete_message(update.effective_chat.id, query.message.message_id)
            except Exception:
                pass
            return
            
        if action == "ban":
            await meme_service.set_ban(uuid, not meme.is_banned)
            if not meme.is_banned and meme.review_chat_id and meme.review_message_id:
                try:
                    await context.bot.delete_message(chat_id=meme.review_chat_id, message_id=meme.review_message_id)
                except Exception:
                    pass
            await query.answer(TEXTS["meme"]["meme_admin"]["alert"]["ban_success"], show_alert=True)
            try:
                await get_meme(update, context, uuid)
            except Exception:
                pass
            return
            
        if action == "verify":
            await meme_service.verify_meme(uuid, True)
            await query.answer(TEXTS["meme"]["meme_admin"]["alert"]["verify_success" if not meme.is_verified else "already_verified"], show_alert=True)
            try:
                await get_meme(update, context, uuid)
            except Exception:
                pass
            return
            
        if action == "edit_title":
            target_chat_id = query.message.chat_id if query.message else user_id
            context.user_data["pending_admin_edit"] = {"uuid": uuid, "mode": "title", "sender_id": sender_id}
            await query.answer()
            await context.bot.send_message(
                chat_id=target_chat_id,
                text=TEXTS["meme"]["ask_title"],
                reply_to_message_id=query.message.message_id if query.message else None,
            )
            return
            
        if action == "edit_tags":
            target_chat_id = query.message.chat_id if query.message else user_id
            context.user_data["pending_admin_edit"] = {"uuid": uuid, "mode": "tags", "sender_id": sender_id}
            await query.answer()
            await context.bot.send_message(
                chat_id=target_chat_id,
                text=TEXTS["meme"]["ask_tags"],
                reply_to_message_id=query.message.message_id if query.message else None,
            )
            return
        
        if action == "refresh":
            await query.answer()
            try:
                await get_meme(update, context, uuid)
            except Exception:
                pass
            return

async def handle_admin_edit_input(update: Update, context: ContextTypes.DEFAULT_TYPE):
    pending = context.user_data.get("pending_admin_edit")
    
    if not pending:
        return
    
    message = update.message
    
    if not message or not message.text:
        return
    
    if message.from_user.id != pending["sender_id"]:
        return
    
    uuid = pending["uuid"]
    mode = pending["mode"]
    
    if mode == "title":
        title = message.text.strip()
        if len(title) < 3 or len(title) > 100:
            await message.reply_text(TEXTS["meme"]["errors"]["error_title_length"])
            context.user_data.pop("pending_admin_edit", None)
            return
        meme = await meme_service.get_meme_full_details(uuid)
        if not meme:
            await message.reply_text(TEXTS["errors"]["not_found"])
            context.user_data.pop("pending_admin_edit", None)
            return
        await meme_service.update_title(uuid, title)
        meme.title = title
        await _refresh_review_message(context, meme, title=meme.title, tags=meme.tags)
        await message.reply_text(TEXTS["meme"]["meme_admin"]["edit_title"]["success"].format(new_title=title), parse_mode="HTML")
        
    elif mode == "tags":
        tags = [tag.strip() for tag in message.text.split("\n") if tag.strip()]
        if not 3 <= len(tags) <= 8:
            await message.reply_text(TEXTS["meme"]["errors"]["error_invalid_tag_count"])
            context.user_data.pop("pending_admin_edit", None)
            return
        for tag in tags:
            if len(tag) > 30:
                await message.reply_text(TEXTS["meme"]["errors"]["error_tag_too_long"].format(tag=tag))
                context.user_data.pop("pending_admin_edit", None)
                return
        meme = await meme_service.get_meme_full_details(uuid)
        if not meme:
            await message.reply_text(TEXTS["errors"]["not_found"])
            context.user_data.pop("pending_admin_edit", None)
            return
        await meme_service.update_tags(uuid, tags)
        meme.tags = tags
        await _refresh_review_message(context, meme, title=meme.title, tags=meme.tags)
        await message.reply_text(TEXTS["meme"]["meme_admin"]["edit_tags"]["success"].format(new_tags=", ".join(tags)), parse_mode="HTML")
        
    context.user_data.pop("pending_admin_edit", None)