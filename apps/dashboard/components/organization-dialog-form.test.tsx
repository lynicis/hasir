
import { afterEach, beforeEach, describe, expect, it, vi } from "bun:test";
import { Visibility } from "@hasir/proto/gen/js/shared/visibility_pb";
import { render, screen, waitFor } from "@testing-library/react";
import { Role } from "@hasir/proto/gen/js/shared/role_pb";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";

import * as registryStoreModule from "@/stores/registry-store";
import * as useClientModule from "@/lib/use-client";
import { spyMethod } from "@/test/spy-method";

import { OrganizationDialogForm } from "./organization-dialog-form";

let toastSuccessSpy: ReturnType<typeof spyMethod>;
let toastErrorSpy: ReturnType<typeof spyMethod>;
let toastSuccess: ReturnType<typeof spyMethod>["spy"];
let toastError: ReturnType<typeof spyMethod>["spy"];
let useClientSpy: ReturnType<typeof spyMethod>;
let useRegistryStoreSpy: ReturnType<typeof spyMethod>;

const mockInvalidateOrganizations = vi.fn();
const mockCreateOrganization = vi.fn();

describe("OrganizationDialogForm", () => {
  beforeEach(() => {
    useClientSpy = spyMethod(useClientModule, "useClient");
    useClientSpy.spy.mockReturnValue({
      createOrganization: mockCreateOrganization,
    } as never);
    useRegistryStoreSpy = spyMethod(registryStoreModule, "useRegistryStore");
    useRegistryStoreSpy.spy.mockImplementation(((
      selector: (state: { invalidateOrganizations: () => void }) => unknown
    ) =>
      selector({
        invalidateOrganizations: mockInvalidateOrganizations,
      })) as never);
    toastSuccessSpy = spyMethod(toast, "success");
    toastErrorSpy = spyMethod(toast, "error");
    toastSuccess = toastSuccessSpy.spy;
    toastError = toastErrorSpy.spy;
    toastSuccess.mockImplementation(() => "" as never);
    toastError.mockImplementation(() => "" as never);
    mockCreateOrganization.mockReset();
    mockInvalidateOrganizations.mockReset();
  });

  afterEach(() => {
    useRegistryStoreSpy.restore();
    useClientSpy.restore();
    toastSuccessSpy.restore();
    toastErrorSpy.restore();
  });

  function setup(open = true) {
    const onOpenChange = vi.fn();
    const onCancel = vi.fn();

    render(
      <OrganizationDialogForm
        open={open}
        onOpenChange={onOpenChange}
        onCancel={onCancel}
      />
    );

    return { onOpenChange, onCancel };
  }

  it("renders step 1 with name and visibility fields when open", () => {
    setup(true);

    expect(
      screen.getByRole("heading", { name: /create organization/i })
    ).toBeInTheDocument();

    expect(screen.getByLabelText(/name/i)).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /public/i })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /private/i })).toBeInTheDocument();
  });

  it("shows validation error when trying to proceed without name", async () => {
    const user = userEvent.setup();
    setup(true);

    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByText(/please enter an organization name/i)
      ).toBeInTheDocument()
    );
  });

  it("navigates to step 2 when Next is clicked with valid data", async () => {
    const user = userEvent.setup();
    setup(true);

    await user.type(screen.getByLabelText(/name/i), "My Organization");
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /invite your friends/i })
      ).toBeInTheDocument()
    );
  });

  it("can add and remove email invites on step 2", async () => {
    const user = userEvent.setup();
    setup(true);

    await user.type(screen.getByLabelText(/name/i), "My Organization");
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(screen.getByText(/no invites yet/i)).toBeInTheDocument()
    );

    await user.click(screen.getByRole("button", { name: /add email/i }));

    await waitFor(() =>
      expect(
        screen.getByPlaceholderText(/friend@example.com/i)
      ).toBeInTheDocument()
    );

    await user.type(
      screen.getByPlaceholderText(/friend@example.com/i),
      "test@example.com"
    );

    const removeButtons = screen.getAllByRole("button");
    const removeButton = removeButtons.find((btn) =>
      btn.querySelector("svg.lucide-x")
    );

    if (removeButton) {
      await user.click(removeButton);
    }

    await waitFor(() =>
      expect(screen.getByText(/no invites yet/i)).toBeInTheDocument()
    );
  });

  it("can navigate back from step 2 to step 1", async () => {
    const user = userEvent.setup();
    setup(true);

    await user.type(screen.getByLabelText(/name/i), "My Organization");
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /invite your friends/i })
      ).toBeInTheDocument()
    );

    const backButton = screen.getByRole("button", { name: /go back/i });
    await user.click(backButton);

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /create organization/i })
      ).toBeInTheDocument()
    );
  });

  it("creates organization with invites when submitted", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = setup(true);

    await user.type(screen.getByLabelText(/name/i), "Test Org");
    await user.click(screen.getByRole("radio", { name: /private/i }));
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /invite your friends/i })
      ).toBeInTheDocument()
    );

    await user.click(screen.getByRole("button", { name: /add email/i }));
    await user.type(
      screen.getByPlaceholderText(/friend@example.com/i),
      "friend@test.com"
    );

    await user.click(screen.getByRole("button", { name: /create & invite/i }));

    await waitFor(() =>
      expect(mockCreateOrganization).toHaveBeenCalledWith({
        name: "Test Org",
        visibility: Visibility.PRIVATE,
        members: [{ email: "friend@test.com", role: Role.READER }],
      })
    );

    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Organization created successfully."
      )
    );
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("creates organization without invites when no emails added", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = setup(true);

    await user.type(screen.getByLabelText(/name/i), "Solo Org");
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /invite your friends/i })
      ).toBeInTheDocument()
    );

    expect(
      screen.getByRole("button", { name: /^create$/i })
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^create$/i }));

    await waitFor(() =>
      expect(mockCreateOrganization).toHaveBeenCalledWith({
        name: "Solo Org",
        visibility: Visibility.PUBLIC,
        members: [],
      })
    );

    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("calls onCancel and resets form when Cancel is clicked", async () => {
    const user = userEvent.setup();
    const { onCancel } = setup(true);

    const nameInput = screen.getByLabelText(/name/i) as HTMLInputElement;
    await user.type(nameInput, "temp-name");

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(onCancel).toHaveBeenCalled();
    expect(nameInput.value).toBe("");
  });

  it("prevents submission with empty email field", async () => {
    const user = userEvent.setup();
    setup(true);

    await user.type(screen.getByLabelText(/name/i), "My Organization");
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /invite your friends/i })
      ).toBeInTheDocument()
    );

    await user.click(screen.getByRole("button", { name: /add email/i }));

    await user.click(screen.getByRole("button", { name: /create & invite/i }));

    await waitFor(() => {
      expect(mockCreateOrganization).not.toHaveBeenCalled();
    });
  });

  it("creates organization with invites and selected roles", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = setup(true);

    await user.type(screen.getByLabelText(/name/i), "Test Org");
    await user.click(screen.getByRole("radio", { name: /private/i }));
    await user.click(screen.getByRole("button", { name: /next/i }));

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: /invite your friends/i })
      ).toBeInTheDocument()
    );

    await user.click(screen.getByRole("button", { name: /add email/i }));
    await user.type(
      screen.getByPlaceholderText(/friend@example.com/i),
      "friend@test.com"
    );


    const roleSelects = screen.getAllByRole("combobox");
    const roleSelect =
      (roleSelects.find((select) =>
        select.getAttribute("aria-label")?.includes("Role")
      ) || roleSelects[roleSelects.length - 1]) as HTMLElement;

    await user.click(roleSelect);
    const authorOption = await screen.findByRole("option", { name: /author/i });
    await user.click(authorOption);

    await user.click(screen.getByRole("button", { name: /create & invite/i }));

    await waitFor(() =>
      expect(mockCreateOrganization).toHaveBeenCalledWith({
        name: "Test Org",
        visibility: Visibility.PRIVATE,
        members: [{ email: "friend@test.com", role: Role.AUTHOR }],
      })
    );

    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
