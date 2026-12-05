package bot

// Inbox metric definitions — ONE definition per number, shared by every surface
// (dashboard card + "Needs you now", sidebar badges, WhatsApp Overview, the
// Conversations list, the Daily Brief snapshot and Meera's lookup tools). A count
// that two screens show must come from the same predicate below, or owners see
// "6 need a reply" on one page and "7" on the next.
//
//   - Needs reply: the number of CONVERSATIONS (bot_id, wa_id) that have at least
//     one open (status='new') staff-inbox event and a visible thread (a message
//     on any channel except Instagram comments, which have no inbox row). It
//     counts customers waiting, not events: two open events on one chat = 1. This
//     is exactly the set of rows the Conversations list flags needs_attention, so
//     "Mark handled" (which closes the chat's events) moves every surface by one.
//   - Hot leads: open (status='new') non-complaint events the bot tagged intent='high' — the
//     same predicate as the Leads page "Hot" pill. Event-level on purpose: the
//     Leads page lists events.
//   - Leads (all time): order + enquiry events, any status.

// needsReplySQL counts conversations needing a reply. Callers append a scope
// clause ("and b.workspace_id=$1" / "and e.bot_id=$1"); with no clause it is
// platform-wide.
const needsReplySQL = `select count(distinct (e.bot_id, e.wa_id))
	  from events e join bots b on b.id = e.bot_id
	 where e.status = 'new'
	   and exists (select 1 from messages m
	                where m.bot_id = e.bot_id and m.wa_id = e.wa_id
	                  and m.channel <> 'instagram_comment')`

// hotLeadsFilter is the Hot-leads predicate over events e (see above).
const hotLeadsFilter = `e.status = 'new' and e.intent = 'high' and e.kind <> 'complaint'`
