package imgui

import (
	"testing"
	"unsafe"
)

// The draw data's command lists, read through Slice, are the windows' own
// draw lists: each element's CData is the pointer Dear ImGui keeps for a
// window, and its command count reads through it. The count is the
// vector's Size: CmdBuffer is a vector of structs, which Slice can't give
// yet (#492).
func TestVectorOfPointersCmdLists(t *testing.T) {
	ctx := CreateContext()
	defer DestroyContextV(ctx)
	io := CurrentIO()
	io.SetIniFilename("") // no imgui.ini
	io.SetBackendFlags(io.BackendFlags() | BackendFlagsRendererHasTextures)
	io.SetDisplaySize(Vec2{X: 640, Y: 360})

	var a, b *DrawList
	for range 3 {
		NewFrame()
		Begin("a")
		Text("one")
		a = WindowDrawList()
		End()
		Begin("b")
		Text("two")
		b = WindowDrawList()
		End()
		Render()
		tex := io.Fonts().TexData() // the atlas, done as a backend would
		if tex.Status() == TextureStatusWantCreate {
			tex.SetTexID(TextureID(1))
		}
		tex.SetStatus(TextureStatusOK)
	}

	lists := CurrentDrawData().CmdLists().Slice()
	if len(lists) != 2 || lists[0].CData != a.CData || lists[1].CData != b.CData {
		t.Fatalf("CmdLists gives %d lists, want the two windows' own", len(lists))
	}
	for i, l := range lists {
		if l.CmdBuffer().Size == 0 {
			t.Errorf("draw list %d has no commands", i)
		}
	}
}

// Each wrapper a vector of pointers is read into is exactly one pointer in
// size, as the C array's elements are: a field added to one would have
// Slice misread the array.
func TestVectorOfPointersElementSize(t *testing.T) {
	for name, size := range map[string]uintptr{
		"DrawList":           unsafe.Sizeof(DrawList{}),
		"DrawListSharedData": unsafe.Sizeof(DrawListSharedData{}),
		"Font":               unsafe.Sizeof(Font{}),
		"FontAtlas":          unsafe.Sizeof(FontAtlas{}),
		"FontConfig":         unsafe.Sizeof(FontConfig{}),
		"TextureData":        unsafe.Sizeof(TextureData{}),
		"Viewport":           unsafe.Sizeof(Viewport{}),
		"ViewportP":          unsafe.Sizeof(ViewportP{}),
		"Window":             unsafe.Sizeof(Window{}),
	} {
		if size != unsafe.Sizeof(uintptr(0)) {
			t.Errorf("%s is %d bytes, not one pointer", name, size)
		}
	}
}

// A vector of pointers gives every element through Slice: once the font
// atlas moves to a new texture, the draw data and the platform IO both list
// the old texture and the new one (#492, #554).
func TestVectorOfPointersSlice(t *testing.T) {
	ctx := CreateContext()
	defer DestroyContextV(ctx)
	io := CurrentIO()
	io.SetIniFilename("") // no imgui.ini
	io.SetBackendFlags(io.BackendFlags() | BackendFlagsRendererHasTextures)
	io.SetDisplaySize(Vec2{X: 640, Y: 360})

	// frame draws text at size, when not 0, and completes the textures'
	// requests as a backend would, reading them through Slice.
	frame := func(size float32) {
		NewFrame()
		if size != 0 {
			Begin("text")
			PushFont(CurrentFont(), size)
			Text("The quick brown fox jumps over the lazy dog")
			PopFont()
			End()
		}
		Render()
		for _, tex := range CurrentPlatformIO().Textures().Slice() {
			if tex.Status() == TextureStatusWantCreate {
				tex.SetTexID(TextureID(tex.UniqueID() + 1))
			}
			tex.SetStatus(TextureStatusOK)
		}
	}

	frame(40)
	if got := CurrentPlatformIO().Textures().Slice(); len(got) != 1 || got[0].CData != io.Fonts().TexData().CData {
		t.Fatalf("first frame: %d textures, want the atlas's alone", len(got))
	}
	frame(0)
	frame(0)
	io.Fonts().CompactCache() // drops the unused size, moving the atlas to a new texture
	frame(0)
	for _, list := range []struct {
		name     string
		textures []TextureData
	}{
		{"platform IO", CurrentPlatformIO().Textures().Slice()},
		{"draw data", CurrentDrawData().Textures().Slice()},
	} {
		if len(list.textures) != 2 {
			t.Fatalf("%s: %d textures after the atlas moved, want 2", list.name, len(list.textures))
		}
		for i, tex := range list.textures {
			if tex.CData == nil {
				t.Errorf("%s: texture %d is nil", list.name, i)
			}
		}
		if list.textures[1].CData != io.Fonts().TexData().CData {
			t.Errorf("%s: the second texture is not the atlas's new one", list.name)
		}
	}
}
