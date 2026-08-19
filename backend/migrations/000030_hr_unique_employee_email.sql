-- hr: email сотрудника должен быть уникален в пределах предприятия.
-- PostgreSQL позволяет несколько NULL в UNIQUE-индексе, поэтому пустые email не мешают.

ALTER TABLE hr.employees
    ADD CONSTRAINT uq_employee_email UNIQUE (enterprise_id, email);

COMMENT ON CONSTRAINT uq_employee_email ON hr.employees IS
    'Email уникален в пределах предприятия. NULL и пустые значения не конфликтуют.';