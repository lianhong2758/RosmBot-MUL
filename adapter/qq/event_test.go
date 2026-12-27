package qq

import "testing"

func TestAttachmentURLs(t *testing.T) {
	c := new(Bot).event(&WebsocketPayload{T: "GROUP_AT_MESSAGE_CREATE", D: []byte(`{"author":{"member_openid":"me"},"id":"m","group_openid":"g","attachments":[{"content_type":"image/png","url":"//example.org/a"},{"content_type":"application/pdf","url":"example.org/b"}]}`)}, "self")
	if c == nil {
		t.Fatal("missing event")
	}
	images, err := c.GetImages()
	if err != nil || len(images) != 1 || images[0] != "https://example.org/a" {
		t.Fatal(images, err)
	}
	files, err := c.GetFiles()
	if err != nil || len(files) != 1 || files[0] != "https://example.org/b" {
		t.Fatal(files, err)
	}
}
