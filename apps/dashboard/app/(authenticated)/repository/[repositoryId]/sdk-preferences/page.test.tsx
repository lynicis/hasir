import type { ReactNode } from "react";

import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createConnectTransport } from "@connectrpc/connect-web";
import { TransportProvider } from "@connectrpc/connect-query";
import * as connectQuery from "@connectrpc/connect-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import * as navigation from "next/navigation";
import { toast } from "sonner";

import { RepositoryContext } from "@/lib/repository-context";
import * as useClientModule from "@/lib/use-client";
import { spyMethod } from "@/test/spy-method";

import SdkPreferencesPage from "./page";

const mockParams = { repositoryId: "test-repo-id" };
const mockRepositoryData = {
  id: "test-repo-id",
  name: "Test Repository",
  organizationId: "test-org-id",
  visibility: 0,
  sdkPreferences: [],
  managedByBuf: false,
  $typeName: "registry.v1.Repository" as const,
};

let useParamsSpy: ReturnType<typeof spyMethod>;
let useQuerySpy: ReturnType<typeof spyMethod>;
let useClientSpy: ReturnType<typeof spyMethod>;
let toastSuccessSpy: ReturnType<typeof spyMethod>;
let toastErrorSpy: ReturnType<typeof spyMethod>;

function RepositoryContextWrapper({
  children,
  repository = mockRepositoryData,
  isLoading = false,
  error = null,
}: {
  children: ReactNode;
  repository?: typeof mockRepositoryData;
  isLoading?: boolean;
  error?: unknown;
}) {
  return (
    <RepositoryContext.Provider value={{ repository, isLoading, error }}>
      {children}
    </RepositoryContext.Provider>
  );
}

describe("SdkPreferencesPage", () => {
  let queryClient: QueryClient;
  const transport = createConnectTransport({
    baseUrl: "http://localhost:3000",
  });

  const wrapper = ({ children }: { children: ReactNode }) => (
    <TransportProvider transport={transport}>
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    </TransportProvider>
  );

  beforeEach(() => {
    useParamsSpy = spyMethod(navigation, "useParams");
    useParamsSpy.spy.mockReturnValue(mockParams as never);
    useQuerySpy = spyMethod(connectQuery, "useQuery");
    useQuerySpy.spy.mockReturnValue({
      data: { id: "org-123" },
      isLoading: false,
    } as never);
    useClientSpy = spyMethod(useClientModule, "useClient");
    useClientSpy.spy.mockReturnValue({
      updateSdkPreferences: vi.fn().mockResolvedValue({}),
    } as never);
    toastSuccessSpy = spyMethod(toast, "success");
    toastErrorSpy = spyMethod(toast, "error");
    toastSuccessSpy.spy.mockImplementation(() => "" as never);
    toastErrorSpy.spy.mockImplementation(() => "" as never);

    queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
      },
    });
  });

  afterEach(() => {
    useParamsSpy.restore();
    useQuerySpy.restore();
    useClientSpy.restore();
    toastSuccessSpy.restore();
    toastErrorSpy.restore();
  });

  function renderWithContext(
    repository = mockRepositoryData,
    isLoading = false,
    error = null
  ) {
    return render(
      <RepositoryContextWrapper
        repository={repository}
        isLoading={isLoading}
        error={error}
      >
        <SdkPreferencesPage />
      </RepositoryContextWrapper>,
      { wrapper }
    );
  }

  it("renders SDK preferences page with all SDK options", () => {
    renderWithContext();

    expect(screen.getByText("SDK Generation Preferences")).toBeInTheDocument();
    expect(
      screen.getByText("Configure which SDKs to generate for this repository")
    ).toBeInTheDocument();

    expect(screen.getByText("Go")).toBeInTheDocument();
    expect(screen.getByText("JavaScript/Typescript")).toBeInTheDocument();

    expect(screen.getAllByText("Protocol Buffers")[0]).toBeInTheDocument();
    expect(screen.getAllByText("Connect-RPC")[0]).toBeInTheDocument();
    expect(screen.getAllByText("gRPC")[0]).toBeInTheDocument();

    expect(screen.getByText("@bufbuild/es")).toBeInTheDocument();
    expect(screen.getByText("protocolbuffers/js")).toBeInTheDocument();
    expect(screen.getByText("@connectrpc/connectrpc")).toBeInTheDocument();
  });

  it("enables language when toggling main switch", async () => {
    const user = userEvent.setup();
    renderWithContext();

    const allSwitches = screen.getAllByRole("switch");
    const goSwitch = allSwitches[0]!;
    await user.click(goSwitch);

    const protocolBuffersSwitch = screen.getAllByLabelText("Protocol Buffers")[0];
    expect(protocolBuffersSwitch).not.toHaveAttribute("data-disabled");
  });

  it("disables sub-options when language is disabled", async () => {
    const user = userEvent.setup();
    renderWithContext();

    const allSwitches = screen.getAllByRole("switch");
    const goSwitch = allSwitches[0]!;

    const protocolBuffersSwitch = screen.getAllByLabelText("Protocol Buffers")[0];
    expect(protocolBuffersSwitch).toHaveAttribute("data-disabled");

    await user.click(goSwitch);
    expect(protocolBuffersSwitch).not.toHaveAttribute("data-disabled");

    await user.click(goSwitch);
    expect(protocolBuffersSwitch).toHaveAttribute("data-disabled");
  });

  it("enables language when a sub-option is toggled on", async () => {
    const user = userEvent.setup();
    renderWithContext();

    const protocolBuffersSwitch = screen.getAllByRole("switch", { name: /protocol buffers/i })[0]!;

    expect(protocolBuffersSwitch).toHaveAttribute("data-disabled");

    const goSwitch = screen.getAllByRole("switch")[0]!;
    await user.click(goSwitch);

    await user.click(protocolBuffersSwitch);

    
    expect(goSwitch).toHaveAttribute("data-checked");
  });

  it("shows save and reset buttons", () => {
    renderWithContext();

    expect(
      screen.getByRole("button", { name: /save configuration/i })
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /reset to defaults/i })
    ).toBeInTheDocument();
  });

  it("displays SDK download section", () => {
    renderWithContext();

    expect(screen.getByText("Download SDK")).toBeInTheDocument();
    expect(
      screen.getByText(/Copy the SDK URL to install the generated SDK package/i)
    ).toBeInTheDocument();
  });

  it("resets configuration when Reset button is clicked", async () => {
    const user = userEvent.setup();
    renderWithContext();

    const goSwitch = screen.getAllByRole("switch")[0]!;
    await user.click(goSwitch);

    expect(goSwitch).toHaveAttribute("data-checked");

    const resetButton = screen.getByRole("button", {
      name: /reset to/i,
    });
    await user.click(resetButton);

    expect(goSwitch).toHaveAttribute("data-unchecked");
  });

  it("shows all preferences disabled when SDK preferences array is empty", () => {
    renderWithContext();

    const allSwitches = screen.getAllByRole("switch");

    const goSwitch = allSwitches[0]!;
    const jsSwitch = allSwitches[1]!;

    expect(goSwitch).toHaveAttribute("data-unchecked");
    expect(jsSwitch).toHaveAttribute("data-unchecked");

    const protocolBuffersSwitch = screen.getAllByLabelText("Protocol Buffers")[0]!;
    expect(protocolBuffersSwitch).toHaveAttribute("data-unchecked");
  });

  it("shows all preferences disabled when SDK preferences is undefined", () => {
    const mockData = {
      id: "test-repo-id",
      name: "Test Repository",
      organizationId: "test-org-id",
      visibility: 0,
      $typeName: "registry.v1.Repository" as const,
    };

    renderWithContext(mockData as typeof mockRepositoryData);

    const allSwitches = screen.getAllByRole("switch");
    const goSwitch = allSwitches[0]!;
    const jsSwitch = allSwitches[1]!;

    expect(goSwitch).toHaveAttribute("data-unchecked");
    expect(jsSwitch).toHaveAttribute("data-unchecked");
  });
});
