
import { getOrganizations } from "@hasir/proto/gen/js/organization/v1/organization-OrganizationService_connectquery";
import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test";
import { Visibility } from "@hasir/proto/gen/js/shared/visibility_pb";
import { render, screen, waitFor } from "@testing-library/react";
import * as connectQuery from "@connectrpc/connect-query";
import { ConnectError, Code } from "@connectrpc/connect";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";

import * as registryStoreModule from "@/stores/registry-store";
import * as useClientModule from "@/lib/use-client";
import { spyMethod } from "@/test/spy-method";

import { RepositoryDialogForm } from "./repository-dialog-form";

let toastSuccessSpy: ReturnType<typeof spyMethod>;
let toastErrorSpy: ReturnType<typeof spyMethod>;
let toastSuccess: ReturnType<typeof spyMethod>["spy"];
let toastError: ReturnType<typeof spyMethod>["spy"];
let useQuerySpy: ReturnType<typeof spyMethod>;
let mockUseQuery: ReturnType<typeof spyMethod>["spy"];
let useClientSpy: ReturnType<typeof spyMethod>;
let mockedUseClient: ReturnType<typeof spyMethod>["spy"];
let useRegistryStoreSpy: ReturnType<typeof spyMethod>;
let mockUseRegistryStore: ReturnType<typeof spyMethod>["spy"];

const mockCreateRepository = vi.fn();

const mockOrganizations = [
  { id: "org-1", name: "Acme Corp" },
  { id: "org-2", name: "Hasir Labs" },
  { id: "org-3", name: "Proto Systems" },
];

describe("RepositoryDialogForm", () => {
  beforeEach(() => {
    useClientSpy = spyMethod(useClientModule, "useClient");
    mockedUseClient = useClientSpy.spy;
    mockedUseClient.mockReturnValue({
      createRepository: mockCreateRepository,
    } as never);
    toastSuccessSpy = spyMethod(toast, "success");
    toastErrorSpy = spyMethod(toast, "error");
    toastSuccess = toastSuccessSpy.spy;
    toastError = toastErrorSpy.spy;
    toastSuccess.mockImplementation(() => "" as never);
    toastError.mockImplementation(() => "" as never);
    useQuerySpy = spyMethod(connectQuery, "useQuery");
    mockUseQuery = useQuerySpy.spy;
    useRegistryStoreSpy = spyMethod(registryStoreModule, "useRegistryStore");
    mockUseRegistryStore = useRegistryStoreSpy.spy;
    mockCreateRepository.mockReset();

    mockUseQuery.mockImplementation(((schema: unknown) => {
      if (schema === getOrganizations) {
        return {
          data: { organizations: mockOrganizations },
          isLoading: false,
          error: null,
        };
      }
      return { data: null, isLoading: false, error: null };
    }) as never);

    mockUseRegistryStore.mockImplementation(((
      selector: (state: unknown) => unknown
    ) =>
      selector({
        organizationsVersion: 0,
        repositoriesVersion: 0,
        invalidateOrganizations: vi.fn(),
        invalidateRepositories: vi.fn(),
      })) as never);
  });

  afterEach(() => {
    useQuerySpy.restore();
    useRegistryStoreSpy.restore();
    useClientSpy.restore();
    toastSuccessSpy.restore();
    toastErrorSpy.restore();
  });

  function setup(open = true) {
    const onOpenChange = vi.fn();
    const onCancel = vi.fn();

    render(
      <RepositoryDialogForm
        open={open}
        onOpenChange={onOpenChange}
        onCancel={onCancel}
      />
    );

    return { onOpenChange, onCancel };
  }

  it("renders dialog with organization, name and visibility fields when open", () => {
    setup(true);

    expect(
      screen.getByRole("heading", { name: /create repository/i })
    ).toBeInTheDocument();

    expect(screen.getByLabelText(/organization/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/name/i)).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /public/i })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /private/i })).toBeInTheDocument();
  });

  it("creates a public repository when submitted with valid data", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = setup(true);

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /create repository/i })
      ).toBeInTheDocument()
    );

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    await user.click(organizationSelect);

    await waitFor(() => {
      const options = screen.getAllByText("Acme Corp");
      return options.length > 0;
    });
    await waitFor(() => { expect(screen.getAllByRole("option").length).toBeGreaterThan(0) });
    const opt1 = screen.getByRole("option", { name: /hasir labs/i }); await user.click(opt1);

    await user.type(
      screen.getByLabelText(/name/i),
      "awesome-repository-example"
    );

    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() =>
      expect(mockCreateRepository).toHaveBeenCalledWith({
        name: "awesome-repository-example",
        organizationId: "org-2",
        visibility: Visibility.PUBLIC,
        managedByBuf: false,
      })
    );

    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Repository created successfully."
      )
    );
    expect(onOpenChange).toHaveBeenCalled();
  });

  it("creates a private repository when private visibility is selected", async () => {
    const user = userEvent.setup();

    setup(true);

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /create repository/i })
      ).toBeInTheDocument()
    );

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    await user.click(organizationSelect);

    await waitFor(() => {
      const options = screen.getAllByText("Acme Corp");
      return options.length > 0;
    });
    const opt2 = screen.getByRole("option", { name: /proto systems/i }); await user.click(opt2);

    await user.type(screen.getByLabelText(/name/i), "secret-repository");
    await user.click(screen.getByRole("radio", { name: /private/i }));
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() =>
      expect(mockCreateRepository).toHaveBeenCalledWith({
        name: "secret-repository",
        organizationId: "org-3",
        visibility: Visibility.PRIVATE,
        managedByBuf: false,
      })
    );
  });

  it("creates a repository with managedByBuf enabled when switch is toggled", async () => {
    const user = userEvent.setup();

    setup(true);

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /create repository/i })
      ).toBeInTheDocument()
    );

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    await user.click(organizationSelect);

    await waitFor(() => {
      const options = screen.getAllByText("Acme Corp");
      return options.length > 0;
    });
    await waitFor(() => { expect(screen.getAllByRole("option").length).toBeGreaterThan(0) });
    const opt1 = screen.getByRole("option", { name: /hasir labs/i }); await user.click(opt1);

    await user.type(screen.getByLabelText(/name/i), "buf-repo");

    const managedByBufSwitch = screen.getByRole("switch", {
      name: /use buf cli/i,
    });
    await user.click(managedByBufSwitch);

    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() =>
      expect(mockCreateRepository).toHaveBeenCalledWith({
        name: "buf-repo",
        organizationId: "org-2",
        visibility: Visibility.PUBLIC,
        managedByBuf: true,
      })
    );
  });

  it("shows an error toast when a ConnectError occurs", async () => {
    const user = userEvent.setup();

    mockCreateRepository.mockRejectedValueOnce(
      new ConnectError("invalid name", Code.InvalidArgument)
    );

    setup(true);

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    await user.click(organizationSelect);
    await waitFor(() => { expect(screen.getAllByRole("option").length).toBeGreaterThan(0) });
    const opt1 = screen.getByRole("option", { name: /hasir labs/i }); await user.click(opt1);

    await user.type(screen.getByLabelText(/name/i), "bad-name");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith("Failed to create repository.")
    );
  });

  it("shows a generic error toast when an unexpected error occurs", async () => {
    const user = userEvent.setup();

    mockCreateRepository.mockRejectedValueOnce(new Error("network error"));

    setup(true);

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    await user.click(organizationSelect);
    const opt3 = screen.getByRole("option", { name: /proto systems/i }); await user.click(opt3);

    await user.type(screen.getByLabelText(/name/i), "any-name");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith("Failed to create repository.")
    );
  });

  it("calls onCancel and resets form when Cancel is clicked", async () => {
    const user = userEvent.setup();
    const { onCancel } = setup(true);

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    await user.click(organizationSelect);
    await waitFor(() => { expect(screen.getAllByRole("option").length).toBeGreaterThan(0) });
    const opt1 = screen.getByRole("option", { name: /hasir labs/i }); await user.click(opt1);

    const nameInput = screen.getByLabelText(/name/i) as HTMLInputElement;
    await user.type(nameInput, "temp-name");

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(onCancel).toHaveBeenCalled();
    expect(nameInput.value).toBe("");
  });

  it("shows validation error when organization is not selected", async () => {
    const user = userEvent.setup();
    setup(true);

    await user.type(screen.getByLabelText(/name/i), "test-repository");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(
        screen.getByText(/please select an organization/i)
      ).toBeInTheDocument();
    });

    expect(mockCreateRepository).not.toHaveBeenCalled();
  });

  it("shows loading state when organizations are being fetched", () => {
    mockUseQuery.mockImplementation(((schema: unknown) => {
      if (schema === getOrganizations) {
        return {
          data: undefined,
          isLoading: true,
          error: null,
        };
      }
      return { data: null, isLoading: false, error: null };
    }) as never);

    setup(true);

    const organizationSelect = screen.getByRole("combobox", {
      name: /organization/i,
    });
    expect(organizationSelect).toBeDisabled();
  });

  it("refetches organizations when organizationsVersion changes", async () => {
    const refetchOrganizations = vi.fn();

    mockUseQuery.mockImplementation(((schema: unknown) => {
      if (schema === getOrganizations) {
        return {
          data: { organizations: mockOrganizations },
          isLoading: false,
          error: null,
          refetch: refetchOrganizations,
        };
      }
      return { data: null, isLoading: false, error: null };
    }) as never);

    mockUseRegistryStore.mockImplementation(((
      selector: (state: unknown) => unknown
    ) =>
      selector({
        organizationsVersion: 1,
        repositoriesVersion: 0,
        invalidateOrganizations: vi.fn(),
        invalidateRepositories: vi.fn(),
      })) as never);

    setup(true);

    await waitFor(() => {
      expect(refetchOrganizations).toHaveBeenCalled();
    });
  });
});
