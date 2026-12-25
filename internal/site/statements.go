package site

// Statements are what the pages promise about how Plop works. Each is written here once, so a
// change in Plop means changing one line.
type Statements struct {
	Summary, Accounts, Queue, Verified, Marked                                 string
	Encrypted, ServerSees, TagNames, Expiry, Direct, STUN, WebCode, OpenSource string
	Kept, Push                                                                 string
}

var say = Statements{
	Summary:  "Send messages, photos and files between your phone and your Windows PC.",
	Accounts: "You need a Plop account. Sign-up isn't open to everyone.",
	Queue:    "If the other device is off or asleep, a send waits on the server until that device collects it or it expires.",
	Verified: "Each file is checked against its SHA-256 checksum before it's saved.",
	Marked:   "Received files are marked as downloaded from the internet, so Windows can warn you before running one.",

	Encrypted:  "Sends are encrypted on the device that sends them, and only the device that receives them can open them.",
	ServerSees: "The server can't read what you send. It does see how big each send is, when it was sent, and which of your devices sent and received it.",
	TagNames:   "The server can read the list of your tags, with their names, their colors and which ones are pinned, so that they stay the same across your devices. It can't see which tags a send or a received item has. A tag you delete, or merge into another, stays in that list for 180 days, so that devices that were away learn about it.",
	Expiry:     "A send that isn't delivered is deleted after the time limit set for your account.",
	Direct:     "Large files go straight between two of your own devices when both are online and can reach each other. Each one then sees the other's IP addresses. The server passes these addresses on so the devices can find each other, including the ones they have in your home network, and doesn't store them. You can turn direct connections off in each device's settings.",
	STUN:       "To set up a direct connection, a device asks Cloudflare's public STUN service what its public address is, so Cloudflare sees that address.",
	WebCode:    "The web app's code comes from the server each time, so someone who controlled the server could serve altered code that reads what you send. This is the usual limit of encryption in a web app.",
	OpenSource: "Plop is open source.",
	Kept:       "The server keeps your user name, a hash of your password (not the password itself) and the names of your devices. Its logs hold user names, network addresses and send IDs, never what you sent. A record of each send, without its contents, is kept for 7 days.",
	Push:       "If you turn on notifications in the web app, the server asks Apple's, Google's, Mozilla's or Microsoft's push service to wake it. That service sees that your browser was woken, when, and by which server, but not what was sent.",
}
