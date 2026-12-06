import { describe, expect, it } from "vitest";
import {
  BackupExportDialog,
  ImportWizardDialog,
  RecycleBinDialog,
  SwitchHistoryDialog,
} from "../index";

describe("@mote/aihub-transfer public exports", () => {
  it("exports import wizard, backup/export, recycle bin, and switch history dialogs", () => {
    expect(ImportWizardDialog).toBeTypeOf("function");
    expect(BackupExportDialog).toBeTypeOf("function");
    expect(RecycleBinDialog).toBeTypeOf("function");
    expect(SwitchHistoryDialog).toBeTypeOf("function");
  });
});
