package transfer

type CopyManifestItem struct {
	Path     string `json:"path"`
	Folder   bool   `json:"folder"`
	Size     int64  `json:"size"`
	NativeID string `json:"nativeId,omitempty"`
	MD5      string `json:"md5,omitempty"`
}
