import { act, screen } from "@testing-library/react";
import { createRef } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { testRender } from "../../ui/testRender";
import { sampleGraph } from "./fixtures";
import { runLayout } from "./layout";
import { NetworkCanvas } from "./NetworkCanvas";
import type { CanvasHandle } from "./NetworkCanvas";

type Handler = (payload: { node: string }) => void;

const renderer = vi.hoisted(() => ({
  handlers: new Map<string, Handler>(),
  camera: { on: vi.fn(), animate: vi.fn(), zoomIn: vi.fn(), zoomOut: vi.fn(), reset: vi.fn() },
  refresh: vi.fn(),
  kill: vi.fn(),
  made: vi.fn(),
}));

vi.mock("sigma", () => ({
  DEFAULT_STYLES: { nodes: {}, edges: {} },
  default: class {
    constructor() {
      renderer.made();
    }

    on(name: string, handler: Handler): void {
      renderer.handlers.set(name, handler);
    }

    refresh = renderer.refresh;
    kill = renderer.kill;

    getCamera(): typeof renderer.camera {
      return renderer.camera;
    }

    getGraph(): object {
      const node = { kind: "memory", name: "a long label", connections: 1, uses: 0 };
      return {
        hasNode: () => true,
        neighbors: () => ["b", "c"],
        getNodeAttributes: () => ({ x: 0, y: 0, node }),
      };
    }

    graphToViewport(): { x: number; y: number } {
      return { x: 0, y: 0 };
    }

    scaleSize(size: number): number {
      return size;
    }

    getNodeDisplayData(id: string): { x: number; y: number } | undefined {
      return id === "a" ? { x: 0.4, y: 0.6 } : undefined;
    }
  },
}));

vi.mock("sigma/rendering", () => ({ layerFill: vi.fn(), sdfCircle: vi.fn(), sdfDiamond: vi.fn() }));

vi.mock("./layout", () => ({ runLayout: vi.fn(), stretchToAspect: vi.fn() }));

const draw = (selectedId: string | null, focused = false): { onSelect: ReturnType<typeof vi.fn>; handle: React.RefObject<CanvasHandle | null>; unmount: () => void } => {
  const onSelect = vi.fn();
  const handle = createRef<CanvasHandle>();
  const { unmount } = testRender(
    <NetworkCanvas
      ref={handle}
      data={sampleGraph()}
      selectedId={selectedId}
      colorBy="project"
      sizeBy="connections"
      ranked={[]}
      highlight={null}
      focused={focused}
      label="Network of 4 items"
      onSelect={onSelect}
    />,
  );
  return { onSelect, handle, unmount };
};

describe("NetworkCanvas", () => {
  let settle: () => void = () => undefined;
  const stop = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
    renderer.handlers.clear();
    vi.mocked(runLayout).mockImplementation((_graph, onSettled) => {
      settle = onSettled;
      return stop;
    });
  });

  it("waits for the layout before drawing, then centres the selection", () => {
    draw("a");
    expect(screen.getByRole("img", { name: "Network of 4 items" })).toHaveAttribute("aria-busy", "true");
    expect(screen.getByRole("status")).toHaveTextContent("Arranging the network");
    expect(renderer.made).not.toHaveBeenCalled();
    act(() => {
      settle();
    });
    expect(renderer.made).toHaveBeenCalledOnce();
    expect(screen.queryByRole("status")).toBeNull();
    expect(renderer.camera.animate).toHaveBeenCalledWith(
      expect.objectContaining({ x: 0.4, y: 0.6 }),
      expect.anything(),
    );
  });

  it("does not move the camera in a focused view", () => {
    draw("a", true);
    act(() => {
      settle();
    });
    expect(renderer.camera.animate).not.toHaveBeenCalled();
  });

  it("reports clicks, repaints on hover, drives the camera and cleans up", () => {
    const { onSelect, handle, unmount } = draw(null);
    act(() => {
      settle();
    });
    renderer.handlers.get("clickNode")?.({ node: "a" });
    renderer.handlers.get("clickStage")?.({ node: "" });
    expect(onSelect.mock.calls).toEqual([["a"], [null]]);
    renderer.refresh.mockClear();
    renderer.handlers.get("enterNode")?.({ node: "a" });
    renderer.handlers.get("leaveNode")?.({ node: "a" });
    expect(renderer.refresh).toHaveBeenCalledTimes(2);
    handle.current?.zoomIn();
    handle.current?.zoomOut();
    handle.current?.fit();
    expect(renderer.camera.zoomIn).toHaveBeenCalled();
    expect(renderer.camera.zoomOut).toHaveBeenCalled();
    expect(renderer.camera.reset).toHaveBeenCalled();
    unmount();
    expect(stop).toHaveBeenCalled();
    expect(renderer.kill).toHaveBeenCalled();
  });
});
