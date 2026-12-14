package theme

const ASCIILogo = " _                 ___\n| |   __ _ ___  _ / __|_ __ ____ _ _ __\n| |__/ _` |_ / || \\__ \\ V  V / _` | '_ \\\n|____\\__,_/__|\\_ |___/\\_/\\_/\\__,_| .__/\n              |__/                 |_|"

func RenderLogo() string { return Text().Bold(true).Render(ASCIILogo) }
