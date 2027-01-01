package agent

// versions lists the SHA-256 of every agent file OpsForge has shipped, oldest
// first, the current one last. A file on disk with one of these was not edited.
// TestShippedVersionsAreRecorded fails until a new version is added here.
var versions = map[string][]string{
	"opsforge.agent.md": {
		"96b4ab6639852e605467e30f45b6828ba41953540cb6dda99f3c4a827620f872",
		"ba274a837a57b6176d3de04109778f0f49080dc26bfa4f0e47d715a0b6c1a128",
		"3ac7e4d59a79584fc1d06925664a3575e9657d5153a33f1e11e7c4368938c70c",
		"ce7b4d6b803818bf8b3d8d928bfbd883aae7f1209ef0b371738b540418dd3a47",
		"4bb6b48336029850b7d0bb5373f42f917c84ba8d4e43064c6ea4999ba7491265",
		"d959a007ad3a5b73205b0e780a6203b3da87927b7466a628b43fe5d1ff5878c4",
	},
	"opsforge.md": {
		"723ff1f0795a860c55990249471e6c15fd95bacc9abae128f889beaa65f2093d",
		"9398f1d6bb7286f705dd13badea4df1fd438ac5ab7294418e00ce3fb52663459",
		"e21958a6de79ba89aa791c3dff493ac214e7f1453519bc2e4894ee1ad8f771dd",
		"52f659b9cd1b9bd9306f4e427cd718c797c34185360d95844e56d992893f3934",
		"4e3a822d307d66831ce73fa0f554540000ad79ec56e13141212cdee5422f2862",
		"5a224d01589cccd2029512ae825eed6646c8349ba1aef7e9671b62e310fb9191",
	},
}
