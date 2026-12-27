"use client";
import { BrandIcon } from "@/components/brand-icon";
import * as Select from "@radix-ui/react-select";
import { Check, ChevronDown } from "lucide-react";

type ChoiceProps = {
  id?: string;
  label: string;
  value: string;
  placeholder?: string;
  className?: string;
  options: ReadonlyArray<{ value: string; label: string }>;
  onChange: (next: string) => void;
};

export function Choice({
  id,
  label,
  value,
  placeholder,
  className = "",
  options,
  onChange,
}: ChoiceProps) {
  return (
    <Select.Root value={value} onValueChange={onChange}>
      <Select.Trigger
        id={id}
        aria-label={label}
        className={"field flex items-center justify-between gap-2 " + className}
      >
        <span className="truncate">
          <Select.Value placeholder={placeholder} />
        </span>
        <Select.Icon>
          <ChevronDown size={16} />
        </Select.Icon>
      </Select.Trigger>
      <Select.Portal>
        <Select.Content
          position="popper"
          sideOffset={5}
          collisionPadding={12}
          className="dashboard-options"
        >
          <Select.Viewport>
            {options.map((item) => (
              <Select.Item key={item.value} value={item.value}>
                <Select.ItemText>
                  {id === "provider" && item.value !== "auto" && (
                    <BrandIcon name={item.value} size={18} />
                  )}{" "}
                  {item.label}
                </Select.ItemText>
                <Select.ItemIndicator>
                  <Check size={15} />
                </Select.ItemIndicator>
              </Select.Item>
            ))}
          </Select.Viewport>
        </Select.Content>
      </Select.Portal>
    </Select.Root>
  );
}
