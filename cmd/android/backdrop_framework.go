package main

// Keep the NSGo v0.5.0 Android runtime fix in the staged Java until a release
// provides it. Cached descendants can still draw a previous pass's segments.
var backdropFrameworkEdits = []frameworkEdit{
	{"import java.util.ArrayList;\n", "", 1},
	{"Releases pooled RenderNodes held by state.", "Releases transient backdrop state held by state.", 1},
	{`        static final class State {
            boolean drawing;
            Source inherited;
            final ArrayList<RenderNode> segments = new ArrayList<>();
            final ArrayList<RenderNode> blurs = new ArrayList<>();
            final Path tempPath = new Path();
            final Rect tempBounds = new Rect();
            final RectF tempRect = new RectF();

            RenderNode segment(int index, int w, int h) {
                while (segments.size() <= index) {
                    RenderNode n = new RenderNode("nsgo-backdrop-seg");
                    n.setClipToBounds(false);
                    segments.add(n);
                }
                RenderNode n = segments.get(index);
                n.setPosition(0, 0, w, h);
                n.setClipToBounds(false);
                return n;
            }

            RenderNode blur(int index, int w, int h) {
                while (blurs.size() <= index) {
                    RenderNode n = new RenderNode("nsgo-backdrop-blur");
                    n.setClipToBounds(true);
                    blurs.add(n);
                }
                RenderNode n = blurs.get(index);
                n.setPosition(0, 0, w, h);
                n.setClipToBounds(true);
                return n;
            }

            void trim(int usedSegs, int usedBlurs) {
                for (int i = segments.size() - 1; i >= usedSegs; i--) {
                    segments.remove(i).discardDisplayList();
                }
                for (int i = blurs.size() - 1; i >= usedBlurs; i--) {
                    blurs.remove(i).discardDisplayList();
                }
            }

            void release() {
                inherited = null;
                trim(0, 0);
            }
        }

`, `        static final class State {
            boolean drawing;
            Source inherited;
            final Path tempPath = new Path();
            final Rect tempBounds = new Rect();
            final RectF tempRect = new RectF();

            // Each draw pass records into fresh RenderNodes rather than pooling
            // across frames: an un-invalidated descendant keeps a cached
            // hardware RenderNode referencing the accumulated segment it
            // inherited on an earlier frame. Reusing a pooled RenderNode at a
            // shifted slot (e.g. when this container redraws alone with
            // inherited == null or after a sibling changes visibility) would
            // record that descendant into a RenderNode it already draws,
            // creating a RenderNode cycle that overflows HWUI's RenderThread
            // stack; discarding pooled nodes would blank the cached backdrop.
            static RenderNode newSegment(int w, int h) {
                RenderNode n = new RenderNode("nsgo-backdrop-seg");
                n.setPosition(0, 0, w, h);
                n.setClipToBounds(false);
                return n;
            }

            static RenderNode newBlur(int w, int h) {
                RenderNode n = new RenderNode("nsgo-backdrop-blur");
                n.setPosition(0, 0, w, h);
                n.setClipToBounds(true);
                return n;
            }

            void release() {
                inherited = null;
            }
        }

`, 1},
	{"                state.trim(0, 0);\n", "", 1},
	{"state.segment(0, w, h)", "State.newSegment(w, h)", 1},
	{"            state.trim(1, 0);\n", "", 1},
	{"                int segIdx = 0, blurIdx = 0;\n", "", 1},
	{"state.segment(segIdx++, w, h)", "State.newSegment(w, h)", 6},
	{"state.blur(blurIdx++, bw, bh)", "State.newBlur(bw, bh)", 1},
	{"                state.trim(segIdx, blurIdx);\n", "", 1},
}
