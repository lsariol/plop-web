package site

// Statements are what the pages promise about how Plop works. Each is written here once, so a
// change in Plop means changing one line.
type Statements struct {
	Summary, Accounts, Queue, Verified, Marked                                 string
	Encrypted, ServerSees, TagNames, Expiry, Direct, STUN, WebCode, OpenSource string
	Kept                                                                       string
}

var say = Statements{
	Summary:  "Send messages, photos and files from your phone to your Windows PC.",
	Accounts: "You need a Plop account. Sign-up isn't open to everyone.",
	Queue:    "If your PC is off or asleep, a send waits on the server until the PC collects it or it expires.",
	Verified: "Each file is checked against its SHA-256 checksum before it's saved.",
	Marked:   "Received files are marked as downloaded from the internet, so Windows can warn you before running one.",

	Encrypted:  "Sends are encrypted on the device that sends them, and only the device that receives them can open them.",
	ServerSees: "The server can't read what you send. It does see how big each send is, when it was sent, and which of your devices sent and received it.",
	TagNames:   "The server can read the names of your tags, so that they stay the same across your devices. Which tags a particular send has is encrypted with it.",
	Expiry:     "A send that isn't delivered is deleted after the time limit set for your account.",
	Direct:     "When two of your own devices connect directly, each one sees the other's IP address.",
	STUN:       "To set up a direct connection, a device asks a public STUN service what its public address is, so that service sees the address.",
	WebCode:    "The web app's code comes from the server each time, so someone who controlled the server could serve altered code that reads what you send. This is the usual limit of encryption in a web app.",
	OpenSource: "Plop is open source.",
	Kept:       "The server keeps your user name, a hash of your password (not the password itself) and the names of your devices. Its logs hold user names, network addresses and send IDs, never what you sent.",
}
