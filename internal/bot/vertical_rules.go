package bot

// verticalFor returns the vertical whose reply rules the bot gets: the bot's own
// mode (bots.vertical), never the workspace's active one, so a Products-mode
// hotel bot in a workspace switched to Pets keeps the generic rules and a Pets
// bot keeps the pet safety rules whatever the toggle says. A self-serve bot
// (Meera) never has vertical rules.
func verticalFor(b *Bot) string {
	if b == nil || b.SelfServe {
		return VerticalNone
	}
	return b.Vertical
}
